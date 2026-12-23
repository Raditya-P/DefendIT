package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/server/logger"
	"defendit/pkg/server/models"
	"defendit/pkg/server/response"
	"defendit/pkg/shell"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	terminalChunk = 32 << 10
	// terminalWindow is how much output may be on the way to a browser that has not confirmed it, so that a
	// Ctrl+C is answered soon even behind endless output.
	terminalWindow       = 512 << 10
	terminalMessageLimit = 128 << 10
	terminalPingPeriod   = 20 * time.Second
	terminalPongWait     = 45 * time.Second
	terminalWriteWait    = 10 * time.Second
)

type terminalDatabase interface {
	GetFlow(ctx context.Context, id int64) (database.Flow, error)
	GetFlowPrimaryContainer(ctx context.Context, flowID int64) (database.Container, error)
}

// FlowTerminalService serves the terminals users open in the sandbox of a flow.
type FlowTerminalService struct {
	db      terminalDatabase
	manager *shell.Manager
	// listed admits the origins the server names; anyOrigin also admits "*".
	listed    *originValidator
	anyOrigin *originValidator
	// authorized is asked again while a connection is open, every pingPeriod.
	authorized func(*gin.Context) bool
	pingPeriod time.Duration
}

// NewFlowTerminalService takes a nil sandbox when terminals are not available.
func NewFlowTerminalService(
	db terminalDatabase, sandbox shell.Sandbox, origins []string, authorized func(*gin.Context) bool,
) *FlowTerminalService {
	named := slices.DeleteFunc(slices.Clone(origins), func(origin string) bool { return origin == "*" })
	s := &FlowTerminalService{
		db: db, listed: newOriginValidator(named), anyOrigin: newOriginValidator(origins),
		authorized: authorized, pingPeriod: terminalPingPeriod,
	}
	if sandbox != nil {
		s.manager = shell.NewManager(sandbox)
	}
	return s
}

// checkOrigin keeps another site from using the cookie of a user to get a shell: a browser sends the cookie by
// itself, so "*" does not count for it. A bearer token is never sent without the caller having it.
func (s *FlowTerminalService) checkOrigin(r *http.Request) bool {
	validator := s.listed
	if r.Header.Get("Authorization") != "" {
		validator = s.anyOrigin
	}
	return validator.validateOrigin(r.Header.Get("Origin"), r.Host)
}

// flow answers the flow of the request to its owner or an administrator of flows, and writes the error
// response otherwise.
func (s *FlowTerminalService) flow(c *gin.Context) (database.Flow, bool) {
	flowID, err := parseFlowIDParam(c)
	if err != nil {
		response.Error(c, response.ErrTerminalsInvalidRequest, err)
		return database.Flow{}, false
	}
	flow, err := s.db.GetFlow(c.Request.Context(), int64(flowID))
	if errors.Is(err, sql.ErrNoRows) ||
		err == nil && flow.UserID != int64(c.GetUint64("uid")) && !slices.Contains(c.GetStringSlice("prm"), "flows.admin") {
		response.Error(c, response.ErrFlowsNotFound, err)
		return database.Flow{}, false
	}
	if err != nil {
		logger.FromContext(c).WithError(err).WithField("flow_id", flowID).Error("error loading flow for a terminal")
		response.Error(c, response.ErrInternal, err)
		return database.Flow{}, false
	}
	if s.manager == nil {
		response.Error(c, response.ErrTerminalsNoSandbox, nil)
		return database.Flow{}, false
	}
	return flow, true
}

// sandbox answers the container a terminal of the flow runs in, empty when there is none to run in.
func (s *FlowTerminalService) sandbox(ctx context.Context, flow database.Flow) (string, error) {
	if flow.Status == database.FlowStatusFinished || flow.Status == database.FlowStatusFailed {
		return "", nil
	}
	cnt, err := s.db.GetFlowPrimaryContainer(ctx, flow.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if cnt.Status != database.ContainerStatusRunning || !cnt.LocalID.Valid {
		return "", nil
	}
	running, err := s.manager.SandboxRunning(ctx, cnt.LocalID.String)
	if err != nil || !running {
		return "", err
	}
	return cnt.LocalID.String, nil
}

func terminalError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, shell.ErrNotFound):
		response.Error(c, response.ErrTerminalsNotFound, err)
	case errors.Is(err, shell.ErrTooMany):
		response.Error(c, response.ErrTerminalsTooMany, err)
	case errors.Is(err, shell.ErrNoSandbox):
		response.Error(c, response.ErrTerminalsNoSandbox, err)
	case errors.Is(err, shell.ErrTitle):
		response.Error(c, response.ErrTerminalsInvalidRequest, err)
	default:
		logger.FromContext(c).WithError(err).Error("error in a flow terminal")
		response.Error(c, response.ErrInternal, err)
	}
}

func convertTerminal(info shell.Info) models.FlowTerminal {
	return models.FlowTerminal{ID: info.ID, Title: info.Title, CreatedAt: info.CreatedAt}
}

// ListTerminals is a function to list the open terminals of a flow
// @Summary List the open terminals of a flow
// @Tags FlowTerminals
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Success 200 {object} response.successResp{data=models.FlowTerminals} "terminals received successful"
// @Failure 403 {object} response.errorResp "terminals not permitted"
// @Failure 404 {object} response.errorResp "flow not found"
// @Failure 500 {object} response.errorResp "internal error on listing terminals"
// @Router /flows/{flowID}/terminals [get]
func (s *FlowTerminalService) ListTerminals(c *gin.Context) {
	flow, ok := s.flow(c)
	if !ok {
		return
	}
	container, err := s.sandbox(c.Request.Context(), flow)
	if err != nil {
		terminalError(c, err)
		return
	}
	out := models.FlowTerminals{Terminals: []models.FlowTerminal{}, SandboxRunning: container != "", Max: shell.MaxPerFlow}
	for _, info := range s.manager.List(flow.ID) {
		out.Terminals = append(out.Terminals, convertTerminal(info))
	}
	response.Success(c, http.StatusOK, out)
}

// OpenTerminal is a function to open a terminal in the sandbox of a flow
// @Summary Open a terminal in the sandbox of a flow
// @Tags FlowTerminals
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Param json body models.OpenFlowTerminal true "title and size"
// @Success 201 {object} response.successResp{data=models.FlowTerminal} "terminal opened successful"
// @Failure 400 {object} response.errorResp "invalid request or the sandbox is not running"
// @Failure 403 {object} response.errorResp "terminals not permitted"
// @Failure 404 {object} response.errorResp "flow not found"
// @Failure 409 {object} response.errorResp "too many terminals"
// @Failure 500 {object} response.errorResp "internal error on opening a terminal"
// @Router /flows/{flowID}/terminals [post]
func (s *FlowTerminalService) OpenTerminal(c *gin.Context) {
	flow, ok := s.flow(c)
	if !ok {
		return
	}
	var req models.OpenFlowTerminal
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, response.ErrTerminalsInvalidRequest, err)
		return
	}
	container, err := s.sandbox(c.Request.Context(), flow)
	if err == nil && container == "" {
		err = shell.ErrNoSandbox
	}
	if err != nil {
		terminalError(c, err)
		return
	}
	info, err := s.manager.Open(
		c.Request.Context(), flow.ID, int64(c.GetUint64("uid")), container, req.Title, req.Cols, req.Rows)
	if err != nil {
		terminalError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, convertTerminal(info))
}

// RenameTerminal is a function to rename a terminal of a flow
// @Summary Rename a terminal
// @Tags FlowTerminals
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Param terminalID path string true "terminal id"
// @Param json body models.RenameFlowTerminal true "new title"
// @Success 200 {object} response.successResp{data=models.FlowTerminal} "terminal renamed successful"
// @Failure 400 {object} response.errorResp "invalid title"
// @Failure 403 {object} response.errorResp "terminals not permitted"
// @Failure 404 {object} response.errorResp "flow or terminal not found"
// @Router /flows/{flowID}/terminals/{terminalID} [put]
func (s *FlowTerminalService) RenameTerminal(c *gin.Context) {
	flow, ok := s.flow(c)
	if !ok {
		return
	}
	var req models.RenameFlowTerminal
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, response.ErrTerminalsInvalidRequest, err)
		return
	}
	info, err := s.manager.Rename(flow.ID, c.Param("terminalID"), req.Title)
	if err != nil {
		terminalError(c, err)
		return
	}
	response.Success(c, http.StatusOK, convertTerminal(info))
}

// CloseTerminal is a function to close a terminal of a flow
// @Summary Close a terminal
// @Tags FlowTerminals
// @Produce json
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Param terminalID path string true "terminal id"
// @Success 200 {object} response.successResp "terminal closed successful"
// @Failure 403 {object} response.errorResp "terminals not permitted"
// @Failure 404 {object} response.errorResp "flow or terminal not found"
// @Router /flows/{flowID}/terminals/{terminalID} [delete]
func (s *FlowTerminalService) CloseTerminal(c *gin.Context) {
	flow, ok := s.flow(c)
	if !ok {
		return
	}
	if err := s.manager.Close(c.Request.Context(), flow.ID, c.Param("terminalID")); err != nil {
		terminalError(c, err)
		return
	}
	response.Success(c, http.StatusOK, gin.H{})
}

// ConnectTerminal is a function to connect to a terminal over a WebSocket
// @Summary Connect to a terminal over a WebSocket
// @Tags FlowTerminals
// @Security BearerAuth
// @Param flowID path int true "flow id" minimum(0)
// @Param terminalID path string true "terminal id"
// @Success 101 "switching protocols"
// @Failure 403 {object} response.errorResp "terminals not permitted"
// @Failure 404 {object} response.errorResp "flow or terminal not found"
// @Router /flows/{flowID}/terminals/{terminalID}/ws [get]
func (s *FlowTerminalService) ConnectTerminal(c *gin.Context) {
	flow, ok := s.flow(c)
	if !ok {
		return
	}
	terminal, err := s.manager.Get(flow.ID, c.Param("terminalID"))
	if err != nil {
		terminalError(c, err)
		return
	}
	upgrader := websocket.Upgrader{CheckOrigin: s.checkOrigin, ReadBufferSize: 4096, WriteBufferSize: terminalChunk}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.FromContext(c).WithError(err).Debug("terminal websocket refused")
		return
	}
	defer conn.Close()

	viewer, replay, err := terminal.Attach()
	if err != nil {
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseTryAgainLater, err.Error()), time.Now().Add(terminalWriteWait))
		return
	}
	defer viewer.Detach()

	s.serveTerminal(c, conn, terminal, viewer, replay)
}

// terminalMessage is a control frame; output and input travel as binary frames.
type terminalMessage struct {
	Type    string `json:"type"`
	Bytes   int64  `json:"bytes,omitempty"`
	Cols    uint   `json:"cols,omitempty"`
	Rows    uint   `json:"rows,omitempty"`
	Code    int    `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

func (s *FlowTerminalService) serveTerminal(
	c *gin.Context, conn *websocket.Conn, terminal *shell.Terminal, viewer *shell.Viewer, replay int,
) {
	var confirmed atomic.Int64
	progress := make(chan struct{}, 1)
	notices := make(chan string, 1)
	gone := make(chan struct{})

	conn.SetReadLimit(terminalMessageLimit)
	alive := func(string) error { return conn.SetReadDeadline(time.Now().Add(terminalPongWait)) }
	_ = alive("")
	conn.SetPongHandler(alive)

	go func() {
		defer close(gone)
		for {
			kind, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_ = alive("")
			if kind == websocket.BinaryMessage {
				if err := terminal.Write(data); errors.Is(err, shell.ErrInputFull) {
					select {
					case notices <- err.Error():
					default:
					}
				}
				continue
			}
			var message terminalMessage
			if json.Unmarshal(data, &message) != nil {
				continue
			}
			switch message.Type {
			case "ack":
				if message.Bytes > 0 {
					confirmed.Add(message.Bytes)
					select {
					case progress <- struct{}{}:
					default:
					}
				}
			case "resize":
				ctx, cancel := context.WithTimeout(context.Background(), terminalWriteWait)
				_ = terminal.Resize(ctx, message.Cols, message.Rows)
				cancel()
			}
		}
	}()

	write := func(kind int, data []byte) error {
		_ = conn.SetWriteDeadline(time.Now().Add(terminalWriteWait))
		return conn.WriteMessage(kind, data)
	}
	control := func(message terminalMessage) error {
		data, err := json.Marshal(message)
		if err != nil {
			return err
		}
		return write(websocket.TextMessage, data)
	}
	if control(terminalMessage{Type: "replay", Bytes: int64(replay)}) != nil {
		return
	}

	ping := time.NewTicker(s.pingPeriod)
	defer ping.Stop()

	var sent int64
	for {
		for window := terminalWindow - (sent - confirmed.Load()); window > 0; window = terminalWindow - (sent - confirmed.Load()) {
			chunk := viewer.Read(int(min(window, terminalChunk)))
			if chunk.Lost && control(terminalMessage{Type: "lost"}) != nil {
				return
			}
			if len(chunk.Data) > 0 {
				if write(websocket.BinaryMessage, chunk.Data) != nil {
					return
				}
				sent += int64(len(chunk.Data))
			}
			if chunk.Ended {
				_ = control(terminalMessage{Type: "exit", Code: chunk.Code})
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, "exit"), time.Now().Add(terminalWriteWait))
				return
			}
			if len(chunk.Data) == 0 {
				break
			}
		}

		select {
		case <-viewer.Ready():
		case <-progress:
		case message := <-notices:
			if control(terminalMessage{Type: "notice", Message: message}) != nil {
				return
			}
		case <-ping.C:
			if !s.authorized(c) {
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "signed out"), time.Now().Add(terminalWriteWait))
				return
			}
			if write(websocket.PingMessage, nil) != nil {
				return
			}
		case <-gone:
			return
		}
	}
}
