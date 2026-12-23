package services

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type terminalDB struct{ status database.FlowStatus }

func (d terminalDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if id != 1 {
		return database.Flow{}, sql.ErrNoRows
	}
	return database.Flow{ID: 1, UserID: 5, Status: d.status}, ctx.Err()
}

func (d terminalDB) GetFlowPrimaryContainer(ctx context.Context, _ int64) (database.Container, error) {
	return database.Container{
		Status: database.ContainerStatusRunning, LocalID: sql.NullString{String: "box", Valid: true},
	}, ctx.Err()
}

// echoSandbox is a shell that prints back what it is typed.
type echoSandbox struct{}

func (echoSandbox) IsContainerRunning(context.Context, string) (bool, error) { return true, nil }

func (echoSandbox) ContainerExecCreate(context.Context, string, client.ExecCreateOptions) (client.ExecCreateResult, error) {
	return client.ExecCreateResult{ID: "e"}, nil
}

func (echoSandbox) ContainerExecAttach(context.Context, string, client.ExecAttachOptions) (client.HijackedResponse, error) {
	ours, program := net.Pipe()
	go func() {
		defer program.Close()
		buf := make([]byte, 4096)
		for {
			n, err := program.Read(buf)
			if err != nil || string(buf[:n]) == "exit\n" {
				return
			}
			if _, err := program.Write(buf[:n]); err != nil {
				return
			}
		}
	}()
	return client.HijackedResponse{Conn: ours, Reader: bufio.NewReader(ours)}, nil
}

func (echoSandbox) ContainerExecInspect(context.Context, string) (client.ExecInspectResult, error) {
	return client.ExecInspectResult{ExitCode: 4}, nil
}

func (echoSandbox) ContainerExecResize(context.Context, string, uint, uint) error { return nil }

func alwaysAuthorized(*gin.Context) bool { return true }

// terminalServer serves the handlers as a user with the given id and privileges.
func terminalServer(t *testing.T, svc *FlowTerminalService) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if c.GetHeader("X-Test-Admin") != "" {
			c.Set("uid", uint64(9))
			c.Set("prm", []string{"flows.admin"})
		} else if c.GetHeader("X-Test-Stranger") != "" {
			c.Set("uid", uint64(9))
		} else {
			c.Set("uid", uint64(5))
		}
	})
	router.GET("/flows/:flowID/terminals", svc.ListTerminals)
	router.POST("/flows/:flowID/terminals", svc.OpenTerminal)
	router.DELETE("/flows/:flowID/terminals/:terminalID", svc.CloseTerminal)
	router.GET("/flows/:flowID/terminals/:terminalID/ws", svc.ConnectTerminal)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

func terminalRequest(t *testing.T, method, url, body, header string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	require.NoError(t, err)
	if header != "" {
		req.Header.Set(header, "1")
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var reply struct {
		Code string `json:"code"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&reply))
	return resp.StatusCode, reply.Code + reply.Data.ID
}

func TestFlowTerminals_OpenTerminal_IsForTheOwnerAndAdminsOfARunningFlow(t *testing.T) {
	for name, tc := range map[string]struct {
		status database.FlowStatus
		path   string
		header string
		code   int
		reply  string
	}{
		"the owner":             {database.FlowStatusWaiting, "/flows/1/terminals", "", 201, ""},
		"an admin of flows":     {database.FlowStatusWaiting, "/flows/1/terminals", "X-Test-Admin", 201, ""},
		"another user":          {database.FlowStatusWaiting, "/flows/1/terminals", "X-Test-Stranger", 404, "Flows.NotFound"},
		"a flow that is absent": {database.FlowStatusWaiting, "/flows/2/terminals", "", 404, "Flows.NotFound"},
		"a finished flow":       {database.FlowStatusFinished, "/flows/1/terminals", "", 400, "Terminals.NoSandbox"},
	} {
		t.Run(name, func(t *testing.T) {
			server := terminalServer(t, NewFlowTerminalService(terminalDB{tc.status}, echoSandbox{}, nil, alwaysAuthorized))

			code, reply := terminalRequest(t, http.MethodPost, server.URL+tc.path, "{}", tc.header)

			assert.Equal(t, tc.code, code)
			if tc.reply != "" {
				assert.Equal(t, tc.reply, reply)
			}
		})
	}
}

func dialTerminal(server *httptest.Server, id string, header http.Header) (*websocket.Conn, int, error) {
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/flows/1/terminals/" + id + "/ws"
	conn, resp, err := websocket.DefaultDialer.Dial(url, header)
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	return conn, status, err
}

func TestFlowTerminals_ConnectTerminal_RefusesAnotherSiteAndAnotherUser(t *testing.T) {
	server := terminalServer(t, NewFlowTerminalService(
		terminalDB{database.FlowStatusWaiting}, echoSandbox{}, []string{"*", "https://ui.example.com"}, alwaysAuthorized))
	_, id := terminalRequest(t, http.MethodPost, server.URL+"/flows/1/terminals", "{}", "")

	for name, tc := range map[string]struct {
		header http.Header
		status int
	}{
		"the server's own page":        {http.Header{"Origin": {server.URL}}, 101},
		"a named origin":               {http.Header{"Origin": {"https://ui.example.com"}}, 101},
		"another site with the cookie": {http.Header{"Origin": {"https://evil.example"}}, 403},
		"another site with a token":    {http.Header{"Origin": {"https://evil.example"}, "Authorization": {"Bearer t"}}, 101},
		"another user of this server":  {http.Header{"Origin": {server.URL}, "X-Test-Stranger": {"1"}}, 404},
	} {
		t.Run(name, func(t *testing.T) {
			conn, status, err := dialTerminal(server, id, tc.header)
			if conn != nil {
				conn.Close()
			}
			assert.Equal(t, tc.status, status, "%v", err)
		})
	}
}

func TestFlowTerminals_ConnectTerminal_ClosesOnceTheUserIsSignedOut(t *testing.T) {
	var signedOut atomic.Bool
	svc := NewFlowTerminalService(terminalDB{database.FlowStatusWaiting}, echoSandbox{}, nil,
		func(*gin.Context) bool { return !signedOut.Load() })
	svc.pingPeriod = 10 * time.Millisecond
	server := terminalServer(t, svc)
	_, id := terminalRequest(t, http.MethodPost, server.URL+"/flows/1/terminals", "{}", "")
	conn, _, err := dialTerminal(server, id, nil)
	require.NoError(t, err)
	defer conn.Close()
	pings := make(chan struct{}, 1000)
	conn.SetPingHandler(func(string) error {
		pings <- struct{}{}
		return nil
	})
	closed := make(chan error, 1)
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				closed <- err
				return
			}
		}
	}()

	for range 3 {
		select {
		case <-pings:
		case err := <-closed:
			t.Fatalf("the connection of a signed-in user ended: %v", err)
		case <-time.After(20 * time.Second):
			t.Fatal("no ping within 20 seconds")
		}
	}
	signedOut.Store(true)

	select {
	case err := <-closed:
		assert.True(t, websocket.IsCloseError(err, websocket.ClosePolicyViolation), "%v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("the connection outlived the session by 20 seconds")
	}
}

func TestFlowTerminals_ConnectTerminal_ReplaysStreamsAndReportsTheExit(t *testing.T) {
	server := terminalServer(t, NewFlowTerminalService(terminalDB{database.FlowStatusWaiting}, echoSandbox{}, nil, alwaysAuthorized))
	_, id := terminalRequest(t, http.MethodPost, server.URL+"/flows/1/terminals", "{}", "")

	// read collects output until it holds want, and answers the text frames passed on the way.
	read := func(conn *websocket.Conn, want string) []string {
		var output strings.Builder
		var frames []string
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(20*time.Second)))
		for !strings.Contains(output.String(), want) && !strings.Contains(strings.Join(frames, ""), want) {
			kind, data, err := conn.ReadMessage()
			require.NoError(t, err, "waiting for %q, got %q and %q", want, output.String(), frames)
			if kind == websocket.TextMessage {
				frames = append(frames, string(data))
				continue
			}
			output.Write(data)
		}
		return frames
	}

	first, _, err := dialTerminal(server, id, nil)
	require.NoError(t, err)
	require.NoError(t, first.WriteMessage(websocket.BinaryMessage, []byte("ls\n")))
	read(first, "ls\n")
	require.NoError(t, first.Close())

	second, _, err := dialTerminal(server, id, nil)
	require.NoError(t, err)
	defer second.Close()
	frames := read(second, "ls\n")
	assert.Equal(t, []string{`{"type":"replay","bytes":3}`}, frames)

	require.NoError(t, second.WriteMessage(websocket.BinaryMessage, []byte("exit\n")))
	read(second, `"exit"`)
}

func TestFlowTerminals_ConnectTerminal_StopsSendingUntilTheBrowserConfirms(t *testing.T) {
	server := terminalServer(t, NewFlowTerminalService(terminalDB{database.FlowStatusWaiting}, echoSandbox{}, nil, alwaysAuthorized))
	_, id := terminalRequest(t, http.MethodPost, server.URL+"/flows/1/terminals", "{}", "")
	conn, _, err := dialTerminal(server, id, nil)
	require.NoError(t, err)
	defer conn.Close()

	chunk := []byte(strings.Repeat("z", 100<<10))
	for range 8 {
		require.NoError(t, conn.WriteMessage(websocket.BinaryMessage, chunk))
	}
	output := make(chan int, 1024)
	go func() {
		defer close(output)
		for {
			kind, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if kind == websocket.BinaryMessage {
				output <- len(data)
			}
		}
	}()
	received := 0
	// collect answers once want bytes have arrived, or with what there is after half a second of silence.
	collect := func(want int) int {
		deadline := time.After(20 * time.Second)
		for {
			select {
			case n, ok := <-output:
				require.True(t, ok, "the connection ended after %d bytes", received)
				received += n
				continue
			case <-time.After(500 * time.Millisecond):
				return received
			case <-deadline:
				t.Fatalf("still receiving after %d of %d bytes", received, want)
			}
		}
	}
	assert.Equal(t, 512<<10, collect(512<<10))

	require.NoError(t, conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"ack","bytes":524288}`)))
	assert.Equal(t, 800<<10, collect(800<<10))
}
