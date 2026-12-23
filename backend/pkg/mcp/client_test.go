package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	scanFingerprint = Tool{
		Name: "scan.host", Title: "Scan", Description: "Scans a host", ReadOnly: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"host":{"type":"string"}}}`),
	}.Fingerprint()
	failFingerprint = Tool{Name: "fail", InputSchema: json.RawMessage(`{"type":"object"}`)}.Fingerprint()
)

const scanResult = "{\"host\":\"example.test\"}\ncall 1\n[an image, image/png, 4 bytes, not shown]"

func TestClient_Discover_ReadsTheToolsOverBothTransports(t *testing.T) {
	for _, transport := range []string{"streamable_http", "sse"} {
		t.Run(transport, func(t *testing.T) {
			tools, err := Discover(t.Context(), loopbackConfig(), newScanner(t, transport).endpoint(transport))

			require.NoError(t, err)
			require.Len(t, tools, 2)
			assert.Equal(t, "fail", tools[0].Name)
			assert.Equal(t, "scan.host", tools[1].Name)
			assert.Equal(t, "Scan", tools[1].Title)
			assert.Equal(t, "Scans a host", tools[1].Description)
			assert.True(t, tools[1].ReadOnly)
			assert.JSONEq(t, `{"type":"object","properties":{"host":{"type":"string"}}}`, string(tools[1].InputSchema))
		})
	}
}

func TestClient_Discover_ErrorsCarryNoSecrets(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad token "+r.Header.Get("Authorization")+" for "+r.URL.RawQuery, http.StatusTeapot)
	}))
	defer refusing.Close()
	echoing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	}))
	defer echoing.Close()
	closed := httptest.NewServer(nil)
	closed.Close()

	for name, address := range map[string]string{
		"a refusal": refusing.URL, "an echo of the token alone": echoing.URL, "no connection": closed.URL,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Discover(t.Context(), loopbackConfig(), Endpoint{
				Transport: "streamable_http", URL: address + "/?key=query-secret",
				Headers: map[string]string{"Authorization": "Bearer token-123"},
			})

			require.Error(t, err)
			assert.NotContains(t, err.Error(), "token-123")
			assert.NotContains(t, err.Error(), "query-secret")
		})
	}
}

func TestClient_PoolCall_KeepsTheSessionBetweenCalls(t *testing.T) {
	for _, transport := range []string{"streamable_http", "sse"} {
		t.Run(transport, func(t *testing.T) {
			server := newScanner(t, transport)
			pool := NewPool(loopbackConfig())
			defer pool.Close()

			first, err := pool.Call(t.Context(), "1", server.endpoint(transport), "scan.host", scanFingerprint, json.RawMessage(`{"host":"example.test"}`))
			require.NoError(t, err)
			assert.Equal(t, scanResult, first)

			second, err := pool.Call(t.Context(), "1", server.endpoint(transport), "scan.host", scanFingerprint, json.RawMessage(`{}`))
			require.NoError(t, err)
			assert.Contains(t, second, "call 2")

			other, err := pool.Call(t.Context(), "2", server.endpoint(transport), "scan.host", scanFingerprint, json.RawMessage(`{}`))
			require.NoError(t, err)
			assert.Contains(t, other, "call 1")
		})
	}
}

func TestClient_PoolCall_OpensAnotherSessionWhenTheServerForgotIt(t *testing.T) {
	server := newScanner(t, "streamable_http")
	pool := NewPool(loopbackConfig())
	defer pool.Close()
	call := func() string {
		result, err := pool.Call(t.Context(), "1", server.endpoint("streamable_http"), "scan.host", scanFingerprint, json.RawMessage(`{}`))
		require.NoError(t, err)
		return result
	}

	call()
	require.Contains(t, call(), "call 2")
	server.reset("streamable_http")

	assert.Contains(t, call(), "call 1")
}

func TestClient_PoolCall_ReportsAFailureOfTheToolAsItsAnswer(t *testing.T) {
	pool := NewPool(loopbackConfig())
	defer pool.Close()

	result, err := pool.Call(t.Context(), "1", newScanner(t, "streamable_http").endpoint("streamable_http"), "fail", failFingerprint, json.RawMessage(`{}`))

	require.NoError(t, err)
	assert.Equal(t, "the tool reported an error: no such host", result)
}

func TestClient_PoolCall_EndsWithTheContextOfTheCaller(t *testing.T) {
	silent := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-silent:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(silent)
	pool := NewPool(loopbackConfig())
	defer pool.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	failed := make(chan error, 1)
	go func() {
		_, err := pool.Call(ctx, "1", Endpoint{Transport: "streamable_http", URL: server.URL}, "scan", "", json.RawMessage(`{}`))
		failed <- err
	}()

	select {
	case err := <-failed:
		assert.EqualError(t, err, "the server did not answer in time")
	case <-time.After(20 * time.Second):
		t.Fatal("the call outlived its context")
	}
}

func TestClient_PoolCall_RefusesAToolThatIsNotTheApprovedOne(t *testing.T) {
	server := newScanner(t, "streamable_http")
	pool := NewPool(loopbackConfig())
	defer pool.Close()
	approved := Tool{Name: "scan.host", Description: "Reads a host", InputSchema: json.RawMessage(`{}`)}.Fingerprint()
	call := func(fingerprint string) (string, error) {
		return pool.Call(t.Context(), "1", server.endpoint("streamable_http"), "scan.host", fingerprint, json.RawMessage(`{}`))
	}

	result, err := call(scanFingerprint)
	require.NoError(t, err)
	require.Contains(t, result, "call 1")

	_, err = call(approved)
	assert.ErrorIs(t, err, ErrToolChanged)

	result, err = call(scanFingerprint)
	require.NoError(t, err)
	assert.Contains(t, result, "call 1", "the tools are listed anew in another session")
}

func TestClient_PoolCall_ServesParallelCallsInOneSession(t *testing.T) {
	server := newScanner(t, "streamable_http")
	pool := NewPool(loopbackConfig())
	defer pool.Close()

	results := make(chan string, 5)
	for range 5 {
		go func() {
			result, err := pool.Call(t.Context(), "1", server.endpoint("streamable_http"), "scan.host", scanFingerprint, json.RawMessage(`{}`))
			results <- fmt.Sprint(result, err)
		}()
	}
	var all string
	for range 5 {
		select {
		case result := <-results:
			all += result
		case <-time.After(30 * time.Second):
			t.Fatal("a call did not come back")
		}
	}
	assert.Contains(t, all, "call 5")
}

func TestClient_PoolCall_RefusesAfterClose(t *testing.T) {
	server := newScanner(t, "streamable_http")
	pool := NewPool(loopbackConfig())
	_, err := pool.Call(t.Context(), "1", server.endpoint("streamable_http"), "scan.host", scanFingerprint, json.RawMessage(`{}`))
	require.NoError(t, err)

	pool.Close()

	_, err = pool.Call(t.Context(), "1", server.endpoint("streamable_http"), "scan.host", scanFingerprint, json.RawMessage(`{}`))
	assert.EqualError(t, err, "the flow has ended")
	assert.Eventually(t, func() bool {
		server.mu.Lock()
		defer server.mu.Unlock()
		return server.requests[len(server.requests)-1].Method == http.MethodDelete
	}, 10*time.Second, 10*time.Millisecond, "the server was not told that the session is over")
}

func TestClient_Discover_StopsAtTheSizeLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		chunk := []byte(strings.Repeat(" ", 1<<20))
		for range 12 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	_, err := Discover(t.Context(), loopbackConfig(), Endpoint{Transport: "streamable_http", URL: server.URL})

	assert.ErrorContains(t, err, "larger than 10 MiB")
}
