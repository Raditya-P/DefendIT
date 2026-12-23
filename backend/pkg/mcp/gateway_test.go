package mcp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"defendit/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGateway_GatewayServers_ReportsWhatEachServerAnswers(t *testing.T) {
	answers := map[string]int{
		"/mitre-attack/healthz": http.StatusOK,
		"/shodan/healthz":       http.StatusNotFound,
		"/virustotal/healthz":   http.StatusServiceUnavailable,
		"/github/healthz":       http.StatusBadGateway,
	}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gateway-key" {
			t.Errorf("%s was asked without the key of the gateway", r.URL.Path)
		}
		w.WriteHeader(answers[r.URL.Path])
	}))
	defer gateway.Close()

	servers := GatewayServers(t.Context(), &config.Config{MCPGatewayURL: gateway.URL + "/", MCPGatewayKey: "gateway-key"})

	got := map[string]GatewayStatus{}
	for _, server := range servers {
		got[server.Name] = server.Status
		assert.Equal(t, gateway.URL+"/"+server.Name+"/mcp", server.URL)
	}
	assert.Equal(t, map[string]GatewayStatus{
		"mitre-attack": "ready", "shodan": "off", "virustotal": "failing", "github": "unreachable",
	}, got)
}

func TestGateway_GatewayServers_AreNoneWithoutAGateway(t *testing.T) {
	assert.Empty(t, GatewayServers(t.Context(), &config.Config{}))
}

func TestGateway_Connection_AddsTheKeyOnlyForTheGateway(t *testing.T) {
	cfg := loopbackConfig()
	cfg.MCPGatewayURL, cfg.MCPGatewayKey = "http://mcp-gateway:8000", "gateway-key"

	for address, want := range map[string]map[string]string{
		"http://mcp-gateway:8000/shodan/mcp":     {"Authorization": "Bearer gateway-key", "X-Trace": "1"},
		"http://mcp-gateway:8001/shodan/mcp":     {"authorization": "Bearer mine", "X-Trace": "1"},
		"https://mcp-gateway:8000/shodan/mcp":    {"authorization": "Bearer mine", "X-Trace": "1"},
		"http://mcp-gateway:80001/shodan/mcp":    {"authorization": "Bearer mine", "X-Trace": "1"},
		"http://evil.test/?http://mcp-gateway:8": {"authorization": "Bearer mine", "X-Trace": "1"},
	} {
		server := storedServer(t, Endpoint{
			Transport: "streamable_http", URL: address, Headers: map[string]string{"authorization": "Bearer mine", "X-Trace": "1"},
		})
		_, ep, err := Connection(cfg, server)
		require.NoError(t, err)
		assert.Equal(t, want, ep.Headers, address)
	}
}

func TestGateway_Discover_ReachesAPrivateAddressOfTheGatewayOnly(t *testing.T) {
	scanner := newScanner(t, TransportStreamableHTTP)
	cfg := &config.Config{MCPGatewayURL: scanner.URL, ProxyURL: "http://127.0.0.1:1"}

	tools, err := Discover(t.Context(), cfg, scanner.endpoint(TransportStreamableHTTP))
	require.NoError(t, err)
	assert.Len(t, tools, 2)
	for _, request := range scanner.requests {
		assert.Contains(t, []string{"", "2025-11-25"}, request.Header.Get("Mcp-Protocol-Version"))
	}

	_, err = Discover(t.Context(), cfg, newScanner(t, TransportStreamableHTTP).endpoint(TransportStreamableHTTP))
	assert.ErrorContains(t, err, "private address")
}
