package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/mcp"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

const maxMCPMessageArgs = 4000

// isMCPTool reports whether a function belongs to an MCP server of the user.
func isMCPTool(name string) bool {
	return strings.HasPrefix(name, mcp.FunctionPrefix)
}

// mcpTool is one approved function of one server.
type mcpTool struct {
	cfg    *config.Config
	db     database.Querier
	pool   *mcp.Pool
	userID int64
	flowID int64
	server database.McpServer
	offer  mcp.Offer
}

// addMCPTools hands an agent every function the user has approved. The servers are not contacted
// before a function is called, so an unreachable one costs a flow nothing.
func (fte *flowToolsExecutor) addMCPTools(ctx context.Context, ce *customExecutor) error {
	servers, err := fte.db.GetUserMcpServers(ctx, fte.userID)
	if err != nil {
		return fmt.Errorf("failed to get the MCP servers of the user: %w", err)
	}

	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		offers, err := mcp.Offers(server)
		if err != nil {
			return err
		}
		for _, offer := range offers {
			name := mcp.FunctionName(server.Name, offer.Name)
			if _, taken := ce.handlers[name]; !offer.Allowed || taken {
				continue
			}
			tool := &mcpTool{
				cfg: fte.cfg, db: fte.db, pool: fte.mcpPool, userID: fte.userID, flowID: fte.flowID,
				server: server, offer: offer,
			}
			ce.definitions = append(ce.definitions, tool.definition(name))
			ce.handlers[name] = tool.Handle
			if ce.messages == nil {
				ce.messages = map[string]func(json.RawMessage) string{}
			}
			ce.messages[name] = tool.message
			if offer.ReadOnly {
				if ce.readOnly == nil {
					ce.readOnly = map[string]bool{}
				}
				ce.readOnly[name] = true
			}
		}
	}
	return nil
}

func (t *mcpTool) definition(name string) llms.FunctionDefinition {
	description := fmt.Sprintf("Function %q of the external MCP server %q", t.offer.Name, t.server.Name)
	if about := strings.TrimSpace(t.server.Description); about != "" {
		description += " (" + about + ")"
	}
	if t.offer.Description != "" {
		description += ". The server describes it so: " + t.offer.Description
	}
	return llms.FunctionDefinition{
		Name: name, Description: description, Parameters: mcp.SimplifySchema(t.offer.InputSchema),
	}
}

func (t *mcpTool) message(args json.RawMessage) string {
	text := string(args)
	if len(text) > maxMCPMessageArgs {
		text = strings.ToValidUTF8(text[:maxMCPMessageArgs], "") + "…"
	}
	return fmt.Sprintf("**%s** on %s\n\n```json\n%s\n```", t.offer.Name, t.server.Name, strings.ReplaceAll(text, "```", "'''"))
}

// Handle calls the server. Whatever goes wrong there is an answer for the agent: an error would
// make the caller run the function again, and it may have had its effect already.
func (t *mcpTool) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	logger := logrus.WithContext(ctx).WithFields(enrichLogrusFields(t.flowID, nil, nil, logrus.Fields{
		"tool": name, "mcp_server": t.server.Name,
	}))

	// The user may have changed the server since the agent got its list of functions.
	server, err := t.db.GetUserMcpServer(ctx, database.GetUserMcpServerParams{ID: t.server.ID, UserID: t.userID})
	if errors.Is(err, sql.ErrNoRows) {
		return t.unavailable("the user has removed the server"), nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get the MCP server: %w", err)
	}
	if !server.Enabled {
		return t.unavailable("the user has switched the server off"), nil
	}
	if !t.allowed(server) {
		return t.unavailable("the user no longer allows it"), nil
	}

	key, endpoint, err := mcp.Connection(t.cfg, server)
	if err != nil {
		return t.unavailable(err.Error()), nil
	}
	result, err := t.pool.Call(ctx, key, endpoint, t.offer.Name, t.offer.Fingerprint, args)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, mcp.ErrToolChanged):
		if _, err := mcp.Check(ctx, t.cfg, t.db, server); err != nil {
			logger.WithError(err).Warn("failed to store the changed functions of an MCP server")
		}
		return t.unavailable(err.Error() + "; they have to allow it again in the settings"), nil
	case err != nil:
		logger.WithError(err).Warn("a call to an MCP server failed")
		return fmt.Sprintf("the MCP server %q failed: %v. The function may or may not have taken effect: "+
			"check before you call it again, or go on without it", t.server.Name, err), nil
	}
	return result, nil
}

func (t *mcpTool) allowed(server database.McpServer) bool {
	offers, err := mcp.Offers(server)
	if err != nil {
		return false
	}
	for _, offer := range offers {
		if offer.Fingerprint == t.offer.Fingerprint {
			return offer.Allowed
		}
	}
	return false
}

func (t *mcpTool) unavailable(reason string) string {
	return fmt.Sprintf("this function is not available: %s. Go on without it", reason)
}
