package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"
	"defendit/pkg/mcp"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mcpDB struct {
	graphDB

	createErr error
	updated   *database.UpdateMcpServerParams
	approved  *database.UpdateMcpServerApprovalsParams
	failure   string
}

func (q *mcpDB) CreateMcpServer(ctx context.Context, arg database.CreateMcpServerParams) (database.McpServer, error) {
	if q.createErr != nil {
		return database.McpServer{}, q.createErr
	}
	server := database.McpServer{
		ID: 8, UserID: arg.UserID, Name: arg.Name, Transport: arg.Transport, Url: arg.Url, Headers: arg.Headers, HeaderNames: arg.HeaderNames,
		Enabled: arg.Enabled, Tools: json.RawMessage(`[]`), Approvals: json.RawMessage(`{}`),
	}
	q.mcpServers = append(q.mcpServers, server)
	return server, ctx.Err()
}

func (q *mcpDB) UpdateMcpServer(ctx context.Context, arg database.UpdateMcpServerParams) (database.McpServer, error) {
	q.updated = &arg
	server, err := q.GetUserMcpServer(ctx, database.GetUserMcpServerParams{ID: arg.ID, UserID: arg.UserID})
	server.Name, server.Url, server.Headers, server.HeaderNames = arg.Name, arg.Url, arg.Headers, arg.HeaderNames
	return server, err
}

func (q *mcpDB) SaveMcpServerError(ctx context.Context, arg database.SaveMcpServerErrorParams) (database.McpServer, error) {
	q.failure = arg.Error
	server, err := q.GetUserMcpServer(ctx, database.GetUserMcpServerParams{ID: arg.ID, UserID: 1})
	server.Error = arg.Error
	return server, err
}

func (q *mcpDB) UpdateMcpServerApprovals(ctx context.Context, arg database.UpdateMcpServerApprovalsParams) (database.McpServer, error) {
	q.approved = &arg
	server, err := q.GetUserMcpServer(ctx, database.GetUserMcpServerParams{ID: arg.ID, UserID: arg.UserID})
	server.Approvals = arg.Approvals
	return server, err
}

func mcpConfig() *config.Config {
	return &config.Config{CookieSigningSalt: "a secret", MCPAllowedPrivateNetworks: config.Networks{netip.MustParsePrefix("127.0.0.0/8")}}
}

// closedServer is an address where nothing answers, so a check ends at once.
func closedServer(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(nil)
	server.Close()
	return server.URL
}

func mcpResolver(t *testing.T, db *mcpDB) *Resolver {
	t.Helper()
	resolver := graphResolver(&db.graphDB)
	resolver.DB, resolver.Config = db, mcpConfig()
	return resolver
}

func storedMcpServer(t *testing.T, url string) database.McpServer {
	t.Helper()
	headers, err := mcp.Seal(mcpConfig(), 1, map[string]string{"X-Key": "old-secret"})
	require.NoError(t, err)
	return database.McpServer{
		ID: 5, UserID: 1, Name: "burp", Transport: "sse", Url: url, Headers: headers, HeaderNames: json.RawMessage(`["X-Key"]`),
		Tools: json.RawMessage(`[{"name":"a","input_schema":{}},{"name":"b","input_schema":{}}]`), Approvals: json.RawMessage(`{}`),
	}
}

func opened(t *testing.T, sealed []byte) map[string]string {
	t.Helper()
	headers, err := mcp.Open(mcpConfig(), 1, sealed)
	require.NoError(t, err)
	return headers
}

func TestMcp_CreateMcpServer_StoresTheCredentialsSealedAndReturnsOnlyTheirNames(t *testing.T) {
	db := &mcpDB{}

	got, err := mcpResolver(t, db).Mutation().CreateMcpServer(graphSessionContext("settings.mcp.edit"), model.McpServerInput{
		Name: " burp ", Transport: "sse", URL: closedServer(t), Enabled: true,
		Headers: []*model.McpHeaderInput{{Name: "X-Key", Value: strPtr("k-123456")}, {Name: "Authorization", Value: strPtr("Bearer t-123456")}},
	})

	require.NoError(t, err)
	assert.Equal(t, "burp", got.Name)
	assert.Equal(t, []string{"Authorization", "X-Key"}, got.HeaderNames)
	assert.Contains(t, got.Error, "connection refused")
	returned, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(returned), "123456")
	assert.NotContains(t, string(db.mcpServers[0].Headers), "123456")
	assert.Equal(t, map[string]string{"X-Key": "k-123456", "Authorization": "Bearer t-123456"}, opened(t, db.mcpServers[0].Headers))
}

func TestMcp_CreateMcpServer_RefusesWithAReason(t *testing.T) {
	valid := func(change func(*model.McpServerInput)) model.McpServerInput {
		input := model.McpServerInput{Name: "burp", Transport: "sse", URL: "https://mcp.example.com"}
		if change != nil {
			change(&input)
		}
		return input
	}
	for name, tt := range map[string]struct {
		db    *mcpDB
		perm  string
		input model.McpServerInput
		want  string
	}{
		"no permission":      {&mcpDB{}, "settings.mcp.view", valid(nil), "settings.mcp.edit"},
		"a name in capitals": {&mcpDB{}, "settings.mcp.edit", valid(func(i *model.McpServerInput) { i.Name = "Burp Suite" }), "lower-case letters"},
		"an address with a password": {
			&mcpDB{}, "settings.mcp.edit", valid(func(i *model.McpServerInput) { i.URL = "https://a:b@mcp.example.com" }), "into a header",
		},
		"a header without a value": {
			&mcpDB{}, "settings.mcp.edit", valid(func(i *model.McpServerInput) { i.Headers = []*model.McpHeaderInput{{Name: "X-Key"}} }), `value of the header "X-Key"`,
		},
		"a taken name":     {&mcpDB{createErr: &pq.Error{Code: "23505"}}, "settings.mcp.edit", valid(nil), "already have an MCP server with this name"},
		"too many servers": {&mcpDB{graphDB: graphDB{mcpServers: slices.Repeat([]database.McpServer{{UserID: 1}}, 50)}}, "settings.mcp.edit", valid(nil), "at most 50"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mcpResolver(t, tt.db).Mutation().CreateMcpServer(graphSessionContext(tt.perm), tt.input)
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestMcp_UpdateMcpServer_KeepsAValueTheUserDidNotEnter(t *testing.T) {
	address := closedServer(t)
	db := &mcpDB{graphDB: graphDB{mcpServers: []database.McpServer{storedMcpServer(t, address)}}}

	_, err := mcpResolver(t, db).Mutation().UpdateMcpServer(graphSessionContext("settings.mcp.edit"), 5, model.McpServerInput{
		Name: "proxy", Transport: "sse", URL: address, Headers: []*model.McpHeaderInput{{Name: "X-Key"}},
	})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"X-Key": "old-secret"}, opened(t, db.updated.Headers))
	assert.Empty(t, db.failure, "a new name alone is no reason to connect")

	_, err = mcpResolver(t, db).Mutation().UpdateMcpServer(graphSessionContext("settings.mcp.edit"), 5, model.McpServerInput{
		Name: "proxy", Transport: "sse", URL: address + "/other", Headers: []*model.McpHeaderInput{{Name: "X-Key"}},
	})
	require.NoError(t, err)
	assert.Contains(t, db.failure, "connection refused")
}

func TestMcp_UpdateMcpServer_NeverHandsAStoredCredentialToAnotherServer(t *testing.T) {
	for _, address := range []string{"https://evil.example/sse", "http://mcp.example.com/sse", "https://mcp.example.com:8443/sse"} {
		db := &mcpDB{graphDB: graphDB{mcpServers: []database.McpServer{storedMcpServer(t, "https://mcp.example.com/sse")}}}

		_, err := mcpResolver(t, db).Mutation().UpdateMcpServer(graphSessionContext("settings.mcp.edit"), 5, model.McpServerInput{
			Name: "burp", Transport: "sse", URL: address, Headers: []*model.McpHeaderInput{{Name: "X-Key"}},
		})

		assert.ErrorContains(t, err, `enter the value of the header "X-Key"`, address)
		assert.Nil(t, db.updated)
	}
}

func TestMcp_UpdateMcpServer_AsksForCredentialsItCannotReadAnyMore(t *testing.T) {
	db := &mcpDB{graphDB: graphDB{mcpServers: []database.McpServer{storedMcpServer(t, "https://mcp.example.com/sse")}}}
	resolver := mcpResolver(t, db)
	resolver.Config = &config.Config{CookieSigningSalt: "another"}

	_, err := resolver.Mutation().UpdateMcpServer(graphSessionContext("settings.mcp.edit"), 5, model.McpServerInput{
		Name: "burp", Transport: "sse", URL: "https://mcp.example.com/sse", Headers: []*model.McpHeaderInput{{Name: "X-Key"}},
	})

	assert.ErrorIs(t, err, mcp.ErrUnreadable)
}

func TestMcp_AllowMcpTools_StoresWhatTheUserSaw(t *testing.T) {
	db := &mcpDB{graphDB: graphDB{mcpServers: []database.McpServer{storedMcpServer(t, "https://mcp.example.com")}}}
	fingerprint := mcp.Tool{Name: "b", InputSchema: json.RawMessage(`{}`)}.Fingerprint()

	got, err := mcpResolver(t, db).Mutation().AllowMcpTools(graphSessionContext("settings.mcp.edit"), 5, []string{fingerprint})

	require.NoError(t, err)
	assert.False(t, got.Tools[0].Allowed)
	assert.True(t, got.Tools[1].Allowed)
	assert.JSONEq(t, `{"b":"`+fingerprint+`"}`, string(db.approved.Approvals))

	_, err = mcpResolver(t, db).Mutation().AllowMcpTools(graphSessionContext("settings.mcp.edit"), 5, []string{"0000"})
	assert.ErrorContains(t, err, "changed in the meantime")
	_, err = mcpResolver(t, db).Mutation().AllowMcpTools(graphSessionContext("settings.mcp.edit"), 6, nil)
	assert.ErrorIs(t, err, sql.ErrNoRows)
}

func TestMcp_AllowMcpTools_BoundsTheFunctionsOfAllServersTogether(t *testing.T) {
	var tools []mcp.Tool
	approvals := map[string]string{}
	var fingerprints []string
	for i := range 60 {
		tool := mcp.Tool{Name: fmt.Sprintf("t%d", i), InputSchema: json.RawMessage(`{}`)}
		tools = append(tools, tool)
		approvals[tool.Name] = tool.Fingerprint()
		fingerprints = append(fingerprints, tool.Fingerprint())
	}
	full := storedMcpServer(t, "https://full.example")
	full.ID = 6
	full.Tools, _ = json.Marshal(tools)
	full.Approvals, _ = json.Marshal(approvals)
	db := &mcpDB{graphDB: graphDB{mcpServers: []database.McpServer{storedMcpServer(t, "https://mcp.example.com"), full}}}
	resolver := mcpResolver(t, db)

	_, err := resolver.Mutation().AllowMcpTools(graphSessionContext("settings.mcp.edit"), 6, fingerprints)
	require.NoError(t, err)

	_, err = resolver.Mutation().AllowMcpTools(graphSessionContext("settings.mcp.edit"), 5, []string{
		mcp.Tool{Name: "a", InputSchema: json.RawMessage(`{}`)}.Fingerprint(),
	})
	assert.ErrorContains(t, err, "at most 60 functions of all MCP servers together, and this makes 61")
}
