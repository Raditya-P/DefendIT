package mcp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func loopbackConfig() *config.Config {
	return &config.Config{
		CookieSigningSalt:         "a secret of this installation",
		MCPAllowedPrivateNetworks: config.Networks{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")},
	}
}

// scanner is an MCP server with a counter in every session, as a browser keeps its page.
type scanner struct {
	*httptest.Server
	mu       sync.Mutex
	handler  http.Handler
	requests []*http.Request
}

func newScanner(t *testing.T, transport string) *scanner {
	t.Helper()
	s := &scanner{}
	s.reset(transport)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Clone(context.Background()))
		handler := s.handler
		s.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer token-123" {
			http.Error(w, "who are you?", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(s.CloseClientConnections)
	t.Cleanup(s.Close)
	return s
}

// reset forgets all sessions, as a restart of the server does.
func (s *scanner) reset(transport string) {
	newServer := func(*http.Request) *sdk.Server {
		var calls atomic.Int32
		server := sdk.NewServer(&sdk.Implementation{Name: "scanner", Version: "1"}, nil)
		server.AddTool(&sdk.Tool{
			Name: "scan.host", Description: "Scans a host",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"host": map[string]any{"type": "string"}}},
			Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, Title: "Scan"},
		}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			call := calls.Add(1)
			return &sdk.CallToolResult{Content: []sdk.Content{
				&sdk.TextContent{Text: string(req.Params.Arguments)},
				&sdk.TextContent{Text: fmt.Sprintf("call %d", call)},
				&sdk.ImageContent{MIMEType: "image/png", Data: []byte("1234")},
			}}, nil
		})
		server.AddTool(&sdk.Tool{Name: "fail", InputSchema: map[string]any{"type": "object"}},
			func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: "no such host"}}}, nil
			})
		return server
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if transport == TransportSSE {
		s.handler = sdk.NewSSEHandler(newServer, nil)
	} else {
		s.handler = sdk.NewStreamableHTTPHandler(newServer, nil)
	}
}

func (s *scanner) endpoint(transport string) Endpoint {
	return Endpoint{Transport: transport, URL: s.URL + "/mcp?key=query-secret", Headers: map[string]string{"Authorization": "Bearer token-123"}}
}

// storeDouble keeps the last check of a server.
type storeDouble struct {
	tools *database.SaveMcpServerToolsParams
	err   *database.SaveMcpServerErrorParams
}

func (s *storeDouble) SaveMcpServerTools(ctx context.Context, arg database.SaveMcpServerToolsParams) (database.McpServer, error) {
	if ctx.Err() != nil {
		return database.McpServer{}, ctx.Err()
	}
	s.tools = &arg
	return database.McpServer{ID: arg.ID, Tools: arg.Tools}, nil
}

func (s *storeDouble) SaveMcpServerError(ctx context.Context, arg database.SaveMcpServerErrorParams) (database.McpServer, error) {
	if ctx.Err() != nil {
		return database.McpServer{}, ctx.Err()
	}
	s.err = &arg
	return database.McpServer{ID: arg.ID, Error: arg.Error}, nil
}
