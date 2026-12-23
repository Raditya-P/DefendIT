//go:build postgres

package database_test

import (
	"database/sql"
	"encoding/json"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMcpServers_UpdateMcpServer_DropsTheToolsOfAnotherAddress(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	owner, stranger := seedUser(t, db), int64(1) // the administrator of a new installation
	created, err := q.CreateMcpServer(t.Context(), database.CreateMcpServerParams{
		Name: "burp", Transport: database.McpTransportSse, Url: "https://a.example", Headers: []byte{1, 2}, HeaderNames: json.RawMessage(`["X-Key"]`),
		Enabled: true, UserID: owner,
	})
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(created.Tools))
	assert.False(t, created.CheckedAt.Valid)

	checked, err := q.SaveMcpServerTools(t.Context(), database.SaveMcpServerToolsParams{Tools: json.RawMessage(`[{"name":"a"}]`), ID: created.ID, Url: "https://a.example"})
	require.NoError(t, err)
	assert.True(t, checked.CheckedAt.Valid)
	_, err = q.UpdateMcpServerApprovals(t.Context(), database.UpdateMcpServerApprovalsParams{Approvals: json.RawMessage(`{"a":"1"}`), ID: created.ID, UserID: owner})
	require.NoError(t, err)

	update := database.UpdateMcpServerParams{
		Name: "proxy", Transport: database.McpTransportSse, Url: "https://a.example", HeaderNames: json.RawMessage(`[]`), Enabled: true, ID: created.ID, UserID: owner,
	}
	same, err := q.UpdateMcpServer(t.Context(), update)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"a"}]`, string(same.Tools))
	assert.JSONEq(t, `{"a":"1"}`, string(same.Approvals))
	assert.Empty(t, same.Headers)

	update.Url = "https://b.example"
	moved, err := q.UpdateMcpServer(t.Context(), update)
	require.NoError(t, err)
	assert.JSONEq(t, `[]`, string(moved.Tools))
	assert.JSONEq(t, `{}`, string(moved.Approvals))

	_, err = q.SaveMcpServerTools(t.Context(), database.SaveMcpServerToolsParams{Tools: json.RawMessage(`[]`), ID: created.ID, Url: "https://a.example"})
	assert.ErrorIs(t, err, sql.ErrNoRows, "a check of the former address comes too late")

	update.UserID = stranger
	_, err = q.UpdateMcpServer(t.Context(), update)
	assert.ErrorIs(t, err, sql.ErrNoRows)
	_, err = q.DeleteMcpServer(t.Context(), database.DeleteMcpServerParams{ID: created.ID, UserID: stranger})
	assert.ErrorIs(t, err, sql.ErrNoRows)
	_, err = q.DeleteMcpServer(t.Context(), database.DeleteMcpServerParams{ID: created.ID, UserID: owner})
	assert.NoError(t, err)
}

func TestMcpServers_SaveMcpServerError_KeepsTheKnownTools(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	created, err := q.CreateMcpServer(t.Context(), database.CreateMcpServerParams{
		Name: "burp", Transport: database.McpTransportStreamableHttp, Url: "https://a.example", HeaderNames: json.RawMessage(`[]`), UserID: seedUser(t, db),
	})
	require.NoError(t, err)
	tools := database.SaveMcpServerToolsParams{Tools: json.RawMessage(`[{"name":"a"}]`), ID: created.ID, Url: created.Url}
	_, err = q.SaveMcpServerTools(t.Context(), tools)
	require.NoError(t, err)

	failed, err := q.SaveMcpServerError(t.Context(), database.SaveMcpServerErrorParams{Error: "no answer", ID: created.ID, Url: created.Url})
	require.NoError(t, err)
	assert.Equal(t, "no answer", failed.Error)
	assert.JSONEq(t, `[{"name":"a"}]`, string(failed.Tools))

	recovered, err := q.SaveMcpServerTools(t.Context(), tools)
	require.NoError(t, err)
	assert.Empty(t, recovered.Error)
}
