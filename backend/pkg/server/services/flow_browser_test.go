package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/livebrowser"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type oneFlow struct{ ownerID int64 }

func (f oneFlow) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if ctx.Err() != nil || id != 4 {
		return database.Flow{}, errors.Join(ctx.Err(), sql.ErrNoRows)
	}
	return database.Flow{ID: 4, UserID: f.ownerID, Status: database.FlowStatusRunning}, nil
}

type fakeBrowsers struct {
	mx      sync.Mutex
	status  livebrowser.Status
	started []int64
	closed  []int64
	changed chan struct{}
}

func (f *fakeBrowsers) State(context.Context, int64) livebrowser.State {
	f.mx.Lock()
	defer f.mx.Unlock()
	return livebrowser.State{Status: f.status}
}

func (f *fakeBrowsers) Start(_ context.Context, flowID int64) (*livebrowser.Session, error) {
	f.mx.Lock()
	f.started = append(f.started, flowID)
	f.status = livebrowser.StatusEnded
	f.mx.Unlock()
	f.changed <- struct{}{}
	return nil, errors.New("all sessions are in use")
}

func (f *fakeBrowsers) Session(int64) (*livebrowser.Session, bool) { return nil, false }

func (f *fakeBrowsers) Close(flowID int64, _ string) {
	f.mx.Lock()
	defer f.mx.Unlock()
	f.closed = append(f.closed, flowID)
}

func (f *fakeBrowsers) Watch(int64) (<-chan struct{}, func()) { return f.changed, func() {} }

func browserServer(t *testing.T, browsers *fakeBrowsers, uid uint64, privileges ...string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	service := NewFlowBrowserService(oneFlow{ownerID: 1}, nil, "https://public.example/x",
		[]string{"*", "https://ui.example"}, func(*gin.Context) bool { return true })
	service.browser = browsers
	return serveBrowser(t, service, uid, privileges...)
}

func serveBrowser(t *testing.T, service *FlowBrowserService, uid uint64, privileges ...string) string {
	t.Helper()
	router := gin.New()
	router.GET("/flows/:flowID/browser/ws", func(c *gin.Context) {
		c.Set("uid", uid)
		c.Set("prm", privileges)
		service.ServeFlowBrowser(c)
	})
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http")
}

func dialBrowser(t *testing.T, address, origin string) (*websocket.Conn, int) {
	t.Helper()
	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	dialer := &websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, response, err := dialer.Dial(address, header)
	if err != nil {
		require.NotNil(t, response, "%v", err)
		return nil, response.StatusCode
	}
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(10*time.Second)))
	return conn, response.StatusCode
}

func nextMessage(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	_, raw, err := conn.ReadMessage()
	require.NoError(t, err)
	var message map[string]any
	require.NoError(t, json.Unmarshal(raw, &message))
	return message
}

func TestFlowBrowserService_ServeFlowBrowser_LetsInTheOwnerAndAnAdminFromItsOwnPagesOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		uid        uint64
		privileges []string
		flow       string
		origin     string
		status     int
	}{
		"the owner":                        {uid: 1, privileges: []string{"flows.view"}, status: http.StatusSwitchingProtocols},
		"an admin":                         {uid: 2, privileges: []string{"flows.admin"}, status: http.StatusSwitchingProtocols},
		"another user":                     {uid: 2, privileges: []string{"flows.view", "flows.edit"}, status: http.StatusForbidden},
		"the owner without the privilege":  {uid: 1, privileges: []string{"flows.create"}, status: http.StatusForbidden},
		"a missing flow":                   {uid: 1, privileges: []string{"flows.admin"}, flow: "5", status: http.StatusNotFound},
		"the public address":               {uid: 1, privileges: []string{"flows.view"}, origin: "https://public.example", status: http.StatusSwitchingProtocols},
		"a listed origin":                  {uid: 1, privileges: []string{"flows.view"}, origin: "https://ui.example", status: http.StatusSwitchingProtocols},
		"another site despite CORS star":   {uid: 1, privileges: []string{"flows.view"}, origin: "https://evil.example", status: http.StatusForbidden},
		"a sandboxed page of another site": {uid: 1, privileges: []string{"flows.view"}, origin: "null", status: http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			flow := tc.flow
			if flow == "" {
				flow = "4"
			}
			address := browserServer(t, &fakeBrowsers{changed: make(chan struct{}, 4)}, tc.uid, tc.privileges...)

			_, status := dialBrowser(t, address+"/flows/"+flow+"/browser/ws", tc.origin)

			assert.Equal(t, tc.status, status)
		})
	}

	t.Run("its own page", func(t *testing.T) {
		address := browserServer(t, &fakeBrowsers{changed: make(chan struct{}, 4)}, 1, "flows.view")

		_, status := dialBrowser(t, address+"/flows/4/browser/ws", "http"+strings.TrimPrefix(address, "ws"))

		assert.Equal(t, http.StatusSwitchingProtocols, status)
	})
}

func TestFlowBrowserService_ServeFlowBrowser_TakesInputOnlyFromWhoMayEditTheFlow(t *testing.T) {
	browsers := &fakeBrowsers{status: livebrowser.StatusNone, changed: make(chan struct{}, 4)}
	viewer, _ := dialBrowser(t, browserServer(t, browsers, 1, "flows.view")+"/flows/4/browser/ws", "")
	assert.Equal(t, map[string]any{"type": "state", "canControl": false, "status": "none"}, nextMessage(t, viewer))

	for _, event := range []string{"start", "close", "navigate"} {
		require.NoError(t, viewer.WriteJSON(map[string]string{"type": event}))
		assert.Equal(t, map[string]any{"type": "error", "message": "you may watch this browser but not control it"},
			nextMessage(t, viewer), event)
	}
	assert.Empty(t, browsers.started)
	assert.Empty(t, browsers.closed)
}

func TestFlowBrowserService_ServeFlowBrowser_StartsAndClosesAndReportsWhatChanged(t *testing.T) {
	browsers := &fakeBrowsers{status: livebrowser.StatusNone, changed: make(chan struct{}, 4)}
	conn, _ := dialBrowser(t, browserServer(t, browsers, 1, "flows.view", "flows.edit")+"/flows/4/browser/ws", "")
	assert.Equal(t, true, nextMessage(t, conn)["canControl"])

	require.NoError(t, conn.WriteJSON(map[string]string{"type": "start"}))
	got := []map[string]any{nextMessage(t, conn), nextMessage(t, conn)}
	assert.ElementsMatch(t, []map[string]any{
		{"type": "state", "canControl": true, "status": "ended"},
		{"type": "error", "message": "all sessions are in use"},
	}, got)

	require.NoError(t, conn.WriteJSON(map[string]string{"type": "navigate", "url": "example.com"}))
	assert.Equal(t, "the browser session has ended", nextMessage(t, conn)["message"])

	require.NoError(t, conn.WriteJSON(map[string]string{"type": "close"}))
	require.NoError(t, conn.WriteJSON(map[string]string{"type": "navigate"}))
	nextMessage(t, conn)
	browsers.mx.Lock()
	defer browsers.mx.Unlock()
	assert.Equal(t, []int64{4}, browsers.started)
	assert.Equal(t, []int64{4}, browsers.closed)
}

func TestFlowBrowserService_ServeFlowBrowser_ClosesOnceTheAccessChanges(t *testing.T) {
	for name, change := range map[string]func(*gin.Context) bool{
		"signed out":                   func(*gin.Context) bool { return false },
		"the right to control is gone": func(c *gin.Context) bool { c.Set("prm", []string{"flows.view"}); return true },
		"the right to watch is gone":   func(c *gin.Context) bool { c.Set("prm", []string{"flows.edit"}); return true },
	} {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int64
			var changed atomic.Bool
			service := NewFlowBrowserService(oneFlow{ownerID: 1}, nil, "", nil, func(c *gin.Context) bool {
				asked.Add(1)
				return !changed.Load() || change(c)
			})
			service.browser = &fakeBrowsers{status: livebrowser.StatusNone, changed: make(chan struct{}, 4)}
			service.accessPeriod = 10 * time.Millisecond
			conn, _ := dialBrowser(t, serveBrowser(t, service, 1, "flows.view", "flows.edit")+"/flows/4/browser/ws", "")
			nextMessage(t, conn)
			require.Eventually(t, func() bool { return asked.Load() >= 3 }, 20*time.Second, time.Millisecond)

			changed.Store(true)
			_, _, err := conn.ReadMessage()

			assert.True(t, websocket.IsCloseError(err, websocket.ClosePolicyViolation), "%v", err)
		})
	}
}
