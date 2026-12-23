package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/database/converter"
	"defendit/pkg/graph/model"
	"defendit/pkg/mcp"

	"github.com/lib/pq"
)

// MUST stay in sync with the frontend form (features/mcp-servers).
const (
	maxServerDescriptionLen = 300
	maxServerURLLen         = 2000

	maxMcpServers = 50
)

// sealedServer is what a user entered, ready for the database.
type sealedServer struct {
	headers     []byte
	headerNames json.RawMessage
}

func sealServer(cfg *config.Config, uid int64, input *model.McpServerInput, stored *database.McpServer) (sealedServer, error) {
	input.Name, input.URL = strings.TrimSpace(input.Name), strings.TrimSpace(input.URL)
	input.Description = strings.Join(strings.Fields(input.Description), " ")
	if err := validateFieldLengths(
		limitedField{"description", input.Description, maxServerDescriptionLen},
		limitedField{"address", input.URL, maxServerURLLen},
	); err != nil {
		return sealedServer{}, err
	}
	if err := errors.Join(mcp.ValidateName(input.Name), mcp.ValidateURL(input.URL)); err != nil {
		return sealedServer{}, err
	}

	headers, err := serverHeaders(cfg, input, stored)
	if err != nil {
		return sealedServer{}, err
	}
	if err := mcp.ValidateHeaders(headers); err != nil {
		return sealedServer{}, err
	}
	sealed, err := mcp.Seal(cfg, uid, headers)
	if err != nil {
		return sealedServer{}, err
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	slices.Sort(names)
	encoded, err := json.Marshal(names)
	if err != nil {
		return sealedServer{}, fmt.Errorf("failed to encode the names of the headers: %w", err)
	}
	return sealedServer{headers: sealed, headerNames: encoded}, nil
}

// serverHeaders fills in the values the user left as they are. Another server never gets them: a
// credential nobody can read could otherwise be sent to an address of one's own.
func serverHeaders(cfg *config.Config, input *model.McpServerInput, stored *database.McpServer) (map[string]string, error) {
	var known map[string]string
	var unreadable error
	if stored != nil && sameOrigin(stored.Url, input.URL) {
		known, unreadable = mcp.Open(cfg, stored.UserID, stored.Headers)
	}

	headers := make(map[string]string, len(input.Headers))
	for _, header := range input.Headers {
		name := strings.TrimSpace(header.Name)
		if _, twice := headers[name]; twice {
			return nil, fmt.Errorf("the header %q is given twice", name)
		}
		if header.Value != nil {
			headers[name] = strings.TrimSpace(*header.Value)
			continue
		}
		value, ok := known[name]
		if !ok {
			if unreadable != nil {
				return nil, unreadable
			}
			return nil, fmt.Errorf("enter the value of the header %q", name)
		}
		headers[name] = value
	}
	return headers, nil
}

func sameOrigin(a, b string) bool {
	first, errFirst := url.Parse(a)
	second, errSecond := url.Parse(b)
	return errFirst == nil && errSecond == nil && first.Scheme == second.Scheme && strings.EqualFold(first.Host, second.Host)
}

func mcpServerError(action string, err error) error {
	var stored *pq.Error
	if errors.As(err, &stored) && stored.Code.Name() == "unique_violation" {
		return errors.New("you already have an MCP server with this name")
	}
	return fmt.Errorf("failed to %s the MCP server: %w", action, err)
}

// approveTools replaces the approvals of a server, unless the agents would get too many functions.
func approveTools(ctx context.Context, db database.Querier, server database.McpServer, fingerprints []string) (json.RawMessage, error) {
	approvals, err := mcp.Approve(server, fingerprints)
	if err != nil {
		return nil, err
	}

	servers, err := db.GetUserMcpServers(ctx, server.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the MCP servers: %w", err)
	}
	allowed := len(fingerprints)
	for _, other := range servers {
		if other.ID == server.ID {
			continue
		}
		offers, err := mcp.Offers(other)
		if err != nil {
			return nil, err
		}
		for _, offer := range offers {
			if offer.Allowed {
				allowed++
			}
		}
	}
	if allowed > mcp.MaxAllowedTools {
		return nil, fmt.Errorf("the agents can take at most %d functions of all MCP servers together, and this makes %d",
			mcp.MaxAllowedTools, allowed)
	}
	return approvals, nil
}

func (r *mutationResolver) checkMcpServer(ctx context.Context, server database.McpServer) (*model.McpServer, error) {
	checked, err := mcp.Check(ctx, r.Config, r.DB, server)
	if err != nil {
		return nil, mcpServerError("check", err)
	}
	return converter.ConvertMcpServer(checked)
}
