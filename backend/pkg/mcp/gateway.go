package mcp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"defendit/pkg/config"
)

const (
	gatewayTimeout = 5 * time.Second
	// The latest version the bundled servers speak. Asked for a later one, the gateway starts a
	// second process of a server only to learn that it does not know it.
	gatewayProtocol = "2025-11-25"
)

type GatewayStatus string

const (
	GatewayReady GatewayStatus = "ready"
	// GatewayOff is a server the gateway was started without, because its credential is missing.
	GatewayOff GatewayStatus = "off"
	// GatewayFailing is a server that is still starting or that stopped several times.
	GatewayFailing     GatewayStatus = "failing"
	GatewayUnreachable GatewayStatus = "unreachable"
)

// GatewayServer is one of the servers behind the MCP gateway of the installation.
type GatewayServer struct {
	Name        string
	Title       string
	Description string
	// Credential names the variable in .env the server needs a value in, if it needs one.
	Credential string
	URL        string
	Status     GatewayStatus
}

// MUST stay in sync with mcp-gateway/configure.mjs.
var gatewayServers = []GatewayServer{
	{
		Name: "mitre-attack", Title: "MITRE ATT&CK",
		Description: "Techniques, groups, software and mitigations of the ATT&CK knowledge base. The data is part of the gateway, so nothing leaves it.",
	},
	{
		Name: "shodan", Title: "Shodan", Credential: "MCP_SHODAN_API_KEY",
		Description: "Open ports, services and known vulnerabilities of hosts on the internet. Shodan sees the addresses that are looked up.",
	},
	{
		Name: "virustotal", Title: "VirusTotal", Credential: "MCP_VIRUSTOTAL_API_KEY",
		Description: "Reputation and analysis of files, URLs, domains and IP addresses. VirusTotal sees what is looked up.",
	},
	{
		Name: "github", Title: "GitHub", Credential: "MCP_GITHUB_TOKEN",
		Description: "Repositories, code search and security alerts, read only and as far as the token reaches.",
	},
}

// GatewayServers returns the servers of the gateway with what each one answers right now, or
// nothing when the installation runs no gateway.
func GatewayServers(ctx context.Context, cfg *config.Config) []GatewayServer {
	base := strings.TrimRight(cfg.MCPGatewayURL, "/")
	if base == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, gatewayTimeout)
	defer cancel()

	servers := make([]GatewayServer, len(gatewayServers))
	var wg sync.WaitGroup
	for i, server := range gatewayServers {
		wg.Go(func() {
			server.URL = base + "/" + server.Name + "/mcp"
			server.Status = gatewayStatus(ctx, cfg, base+"/"+server.Name+"/healthz")
			servers[i] = server
		})
	}
	wg.Wait()
	return servers
}

func gatewayStatus(ctx context.Context, cfg *config.Config, address string) GatewayStatus {
	client, err := newHTTPClient(cfg, Endpoint{URL: address, Headers: gatewayHeaders(cfg, address, nil)})
	if err != nil {
		return GatewayUnreachable
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return GatewayUnreachable
	}
	resp, err := client.Do(req)
	if errors.Is(err, context.DeadlineExceeded) {
		// The gateway answers once the server does.
		return GatewayFailing
	}
	if err != nil {
		return GatewayUnreachable
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	switch resp.StatusCode {
	case http.StatusOK:
		return GatewayReady
	case http.StatusNotFound:
		return GatewayOff
	case http.StatusServiceUnavailable:
		return GatewayFailing
	default:
		return GatewayUnreachable
	}
}

func atGateway(cfg *config.Config, address string) bool {
	gateway, err := url.Parse(cfg.MCPGatewayURL)
	if err != nil || gateway.Host == "" {
		return false
	}
	target, err := url.Parse(address)
	return err == nil && target.Scheme == gateway.Scheme && strings.EqualFold(target.Host, gateway.Host)
}

// gatewayHeaders adds the key of the gateway for an address on it. The key belongs to the
// installation, so it takes the place of whatever a user entered.
func gatewayHeaders(cfg *config.Config, address string, headers map[string]string) map[string]string {
	if cfg.MCPGatewayKey == "" || !atGateway(cfg, address) {
		return headers
	}
	complete := map[string]string{"Authorization": "Bearer " + cfg.MCPGatewayKey}
	for name, value := range headers {
		if !strings.EqualFold(name, "Authorization") {
			complete[name] = value
		}
	}
	return complete
}
