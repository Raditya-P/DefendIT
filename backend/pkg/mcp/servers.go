package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"defendit/pkg/config"
	"defendit/pkg/database"
)

// Store is the part of the database a check of a server writes to.
type Store interface {
	SaveMcpServerTools(ctx context.Context, arg database.SaveMcpServerToolsParams) (database.McpServer, error)
	SaveMcpServerError(ctx context.Context, arg database.SaveMcpServerErrorParams) (database.McpServer, error)
}

// Offer is a tool of a stored server with the decision of the user.
type Offer struct {
	Tool
	Fingerprint string
	Allowed     bool
	// Changed marks a tool the user had approved in another form.
	Changed bool
}

// Offers returns the tools of a server as of its last check.
func Offers(server database.McpServer) ([]Offer, error) {
	var tools []Tool
	if err := json.Unmarshal(server.Tools, &tools); err != nil {
		return nil, fmt.Errorf("failed to read the tools of the MCP server %q: %w", server.Name, err)
	}
	approvals := map[string]string{}
	if err := json.Unmarshal(server.Approvals, &approvals); err != nil {
		return nil, fmt.Errorf("failed to read the approvals of the MCP server %q: %w", server.Name, err)
	}

	offers := make([]Offer, 0, len(tools))
	for _, tool := range tools {
		fingerprint := tool.Fingerprint()
		approved, known := approvals[tool.Name]
		offers = append(offers, Offer{
			Tool: tool, Fingerprint: fingerprint,
			Allowed: known && approved == fingerprint, Changed: known && approved != fingerprint,
		})
	}
	return offers, nil
}

// Approve returns the approvals to store when a user allows exactly the tools with the given
// fingerprints. A fingerprint the server does not offer stands for a tool that changed while the
// user was looking at it.
func Approve(server database.McpServer, fingerprints []string) (json.RawMessage, error) {
	offers, err := Offers(server)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(offers))
	for _, offer := range offers {
		names[offer.Fingerprint] = offer.Name
	}
	approvals := make(map[string]string, len(fingerprints))
	for _, fingerprint := range fingerprints {
		name, ok := names[fingerprint]
		if !ok {
			return nil, errors.New("a function of the server has changed in the meantime; look at the list again")
		}
		approvals[name] = fingerprint
	}
	return json.Marshal(approvals)
}

// Connection returns the endpoint of a stored server and the key of its sessions.
func Connection(cfg *config.Config, server database.McpServer) (string, Endpoint, error) {
	headers, err := Open(cfg, server.UserID, server.Headers)
	if err != nil {
		return "", Endpoint{}, err
	}
	sum := sha256.New()
	fmt.Fprintf(sum, "%d\n%s\n%s\n", server.ID, server.Transport, server.Url)
	sum.Write(server.Headers)
	key := hex.EncodeToString(sum.Sum(nil))
	return key, Endpoint{Transport: string(server.Transport), URL: server.Url, Headers: gatewayHeaders(cfg, server.Url, headers)}, nil
}

// Check asks a server for its tools and stores the answer. A server that cannot be reached keeps
// the tools it had, and the reason is part of the returned record, not an error.
func Check(ctx context.Context, cfg *config.Config, store Store, server database.McpServer) (database.McpServer, error) {
	_, ep, err := Connection(cfg, server)
	var tools []Tool
	if err == nil {
		tools, err = Discover(ctx, cfg, ep)
	}
	if ctx.Err() != nil {
		return database.McpServer{}, ctx.Err()
	}
	if err != nil {
		return store.SaveMcpServerError(ctx, database.SaveMcpServerErrorParams{Error: err.Error(), ID: server.ID, Url: server.Url})
	}

	encoded, err := json.Marshal(tools)
	if err != nil {
		return database.McpServer{}, fmt.Errorf("failed to encode the tools of the MCP server %q: %w", server.Name, err)
	}
	return store.SaveMcpServerTools(ctx, database.SaveMcpServerToolsParams{Tools: encoded, ID: server.ID, Url: server.Url})
}
