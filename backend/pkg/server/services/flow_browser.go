package services

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/livebrowser"
	"defendit/pkg/server/logger"
	"defendit/pkg/server/response"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	browserReadLimit    = 64 * 1024
	browserInputBacklog = 256
	browserWriteTimeout = 10 * time.Second
	browserPongTimeout  = 60 * time.Second
	browserRefresh      = 5 * time.Second
	browserAccessPeriod = 20 * time.Second
)

// flowBrowsers is what the service needs of the live browser.
type flowBrowsers interface {
	State(ctx context.Context, flowID int64) livebrowser.State
	Start(ctx context.Context, flowID int64) (*livebrowser.Session, error)
	Session(flowID int64) (*livebrowser.Session, bool)
	Close(flowID int64, reason string)
	Watch(flowID int64) (<-chan struct{}, func())
}

type flowGetter interface {
	GetFlow(ctx context.Context, id int64) (database.Flow, error)
}

type FlowBrowserService struct {
	db      flowGetter
	browser flowBrowsers
	origins []string
	// reauthenticate reads the credentials of a request again; it is asked every accessPeriod
	// while a connection is open.
	reauthenticate func(*gin.Context) bool
	accessPeriod   time.Duration
}

func NewFlowBrowserService(
	db flowGetter, browser *livebrowser.Manager, publicURL string, corsOrigins []string,
	reauthenticate func(*gin.Context) bool,
) *FlowBrowserService {
	// The wildcard of CORS_ORIGINS is no permission here: a page of any origin could otherwise
	// drive the browser with the cookie of the user who opens it.
	origins := slices.DeleteFunc(slices.Clone(corsOrigins), func(o string) bool { return strings.Contains(o, "*") })
	if parsed, err := url.Parse(publicURL); err == nil && parsed.Host != "" {
		origins = append(origins, parsed.Scheme+"://"+parsed.Host)
	}
	return &FlowBrowserService{
		db: db, browser: browser, origins: origins,
		reauthenticate: reauthenticate, accessPeriod: browserAccessPeriod,
	}
}

func (s *FlowBrowserService) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || slices.Contains(s.origins, origin) {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && strings.EqualFold(parsed.Host, r.Host)
}

// browserAccess says what the caller of a request may do with the browser of a flow.
func browserAccess(c *gin.Context, flow database.Flow) (watch, control bool) {
	privileges := c.GetStringSlice("prm")
	if slices.Contains(privileges, "flows.admin") {
		return true, true
	}
	watch = uint64(flow.UserID) == c.GetUint64("uid") && slices.Contains(privileges, "flows.view")
	return watch, watch && slices.Contains(privileges, "flows.edit")
}

type browserState struct {
	Type       string `json:"type"`
	CanControl bool   `json:"canControl"`
	livebrowser.State
}

type browserFrame struct {
	Type   string `json:"type"`
	ID     int64  `json:"id"`
	Data   []byte `json:"data"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type browserFailure struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ServeFlowBrowser streams the live browser of a flow and takes the input of the user.
//
// @Summary Watch and control the live browser of a flow over a WebSocket
// @Tags Flows
// @Security BearerAuth
// @Param flowID path int true "flow id"
// @Success 101 "switching to the WebSocket protocol"
// @Failure 403 {object} response.errorResp "not permitted or origin not allowed"
// @Failure 404 {object} response.errorResp "flow not found"
// @Router /flows/{flowID}/browser/ws [get]
func (s *FlowBrowserService) ServeFlowBrowser(c *gin.Context) {
	flowID, err := strconv.ParseInt(c.Param("flowID"), 10, 64)
	if err != nil {
		response.Error(c, response.ErrFlowsInvalidRequest, err)
		return
	}
	flow, err := s.db.GetFlow(c.Request.Context(), flowID)
	if err != nil {
		response.Error(c, response.ErrFlowsNotFound, err)
		return
	}
	watch, control := browserAccess(c, flow)
	if !watch {
		response.Error(c, response.ErrNotPermitted, errors.New("not permitted to view this flow"))
		return
	}

	upgrader := websocket.Upgrader{CheckOrigin: s.checkOrigin}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.FromContext(c).WithError(err).Debug("failed to upgrade the live browser connection")
		return
	}
	defer conn.Close()

	s.serve(c.Request.Context(), conn, flowID, control, func() bool {
		if !s.reauthenticate(c) {
			return false
		}
		watch, controlNow := browserAccess(c, flow)
		return watch && controlNow == control
	})
}

// serve ends the connection once sameAccess is false; the page connects again with the access it has then.
func (s *FlowBrowserService) serve(
	ctx context.Context, conn *websocket.Conn, flowID int64, canControl bool, sameAccess func() bool,
) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	changed, unwatch := s.browser.Watch(flowID)
	defer unwatch()

	var viewer *livebrowser.Viewer
	var watched *livebrowser.Session
	defer func() {
		if viewer != nil {
			viewer.Close()
		}
	}()

	acks := make(chan struct{}, browserInputBacklog)
	events := make(chan livebrowser.Event, browserInputBacklog)
	failures := make(chan string, 16)
	go s.read(ctx, cancel, conn, acks, events)
	go s.act(ctx, flowID, canControl, events, failures)

	write := func(message any) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(browserWriteTimeout))
		return conn.WriteJSON(message) == nil
	}
	var sent browserState
	sendState := func() bool {
		state := browserState{Type: "state", CanControl: canControl, State: s.browser.State(ctx, flowID)}
		if reflect.DeepEqual(state, sent) {
			return true
		}
		sent = state
		return write(state)
	}
	follow := func() {
		session, ok := s.browser.Session(flowID)
		if !ok {
			session = nil
		}
		if session == watched {
			return
		}
		if viewer != nil {
			viewer.Close()
			viewer = nil
		}
		if watched = session; session != nil {
			viewer = session.Watch()
		}
	}

	follow()
	if !sendState() {
		return
	}

	ticker := time.NewTicker(browserRefresh)
	defer ticker.Stop()
	access := time.NewTicker(s.accessPeriod)
	defer access.Stop()
	for {
		var ready <-chan struct{}
		if viewer != nil {
			ready = viewer.Ready()
		}
		ok := true
		select {
		case <-ctx.Done():
			return
		case <-changed:
			follow()
			ok = sendState()
		case <-ticker.C:
			follow()
			ok = sendState() &&
				conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(browserWriteTimeout)) == nil
		case <-access.C:
			if !sameAccess() {
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "access changed"),
					time.Now().Add(browserWriteTimeout))
				return
			}
		case <-acks:
			if viewer != nil {
				viewer.Ack()
			}
		case <-ready:
			if frame, has := viewer.Take(); has {
				ok = write(browserFrame{
					Type: "frame", ID: frame.ID, Data: frame.Data, Width: frame.Width, Height: frame.Height,
				})
			}
		case message := <-failures:
			ok = write(browserFailure{Type: "error", Message: message})
		}
		if !ok {
			return
		}
	}
}

// read keeps acknowledgements apart from input, which may wait long for the page.
func (s *FlowBrowserService) read(
	ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn,
	acks chan<- struct{}, events chan<- livebrowser.Event,
) {
	defer cancel()

	conn.SetReadLimit(browserReadLimit)
	alive := func(string) error { return conn.SetReadDeadline(time.Now().Add(browserPongTimeout)) }
	conn.SetPongHandler(alive)
	for ctx.Err() == nil {
		_ = alive("")
		var event livebrowser.Event
		if err := conn.ReadJSON(&event); err != nil {
			return
		}
		if event.Type == "ack" {
			select {
			case acks <- struct{}{}:
			default:
			}
			continue
		}
		// A page that does not take input must not make it pile up.
		select {
		case events <- event:
		default:
		}
	}
}

// act carries out the input of the viewer, one event at a time.
func (s *FlowBrowserService) act(
	ctx context.Context, flowID int64, canControl bool, events <-chan livebrowser.Event, failures chan<- string,
) {
	for {
		var event livebrowser.Event
		select {
		case <-ctx.Done():
			return
		case event = <-events:
		}

		var err error
		switch {
		case !canControl:
			err = errors.New("you may watch this browser but not control it")
		case event.Type == "start":
			_, err = s.browser.Start(ctx, flowID)
		case event.Type == "close":
			s.browser.Close(flowID, livebrowser.ReasonClosed)
		default:
			session, ok := s.browser.Session(flowID)
			if !ok {
				err = livebrowser.ErrSessionGone
				break
			}
			err = session.Input(ctx, event)
		}
		if err != nil && ctx.Err() == nil {
			select {
			case failures <- err.Error():
			default:
			}
		}
	}
}
