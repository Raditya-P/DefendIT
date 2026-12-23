package tools

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recallDB struct {
	database.Querier

	calls  []database.Toolcall
	search database.SearchFlowToolcallsParams
}

func (q *recallDB) SearchFlowToolcalls(
	ctx context.Context, arg database.SearchFlowToolcallsParams,
) ([]database.Toolcall, error) {
	q.search = arg
	return q.calls, ctx.Err()
}

func (q *recallDB) GetFlowToolcall(ctx context.Context, arg database.GetFlowToolcallParams) (database.Toolcall, error) {
	for _, call := range q.calls {
		if call.ID == arg.ID && call.FlowID == arg.FlowID {
			return call, ctx.Err()
		}
	}
	return database.Toolcall{}, sql.ErrNoRows
}

func recordedCall(id int64, output string) database.Toolcall {
	return database.Toolcall{
		ID: id, FlowID: 7, Name: TerminalToolName, Status: database.ToolcallStatusFinished,
		Args:      mustJSON(map[string]any{"input": "nmap -sV 10.0.0.5", "message": "Scan."}),
		Result:    output,
		SubtaskID: sql.NullInt64{Int64: 4, Valid: true},
		CreatedAt: sql.NullTime{Time: time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), Valid: true},
	}
}

func recall(t *testing.T, db *recallDB, name string, args map[string]any) string {
	t.Helper()
	result, err := NewRecallTool(7, db).Handle(t.Context(), name, mustJSON(args))
	require.NoError(t, err)
	return result
}

func TestRecall_Search_AsksForThisFlowWithEscapedWords(t *testing.T) {
	db := &recallDB{}

	recall(t, db, SearchToolCallsToolName, map[string]any{
		"query": "a_b 100% x", "tool": "terminal", "subtask_id": 4, "before_id": 90, "limit": 500,
		"since": "2026-03-01T00:00:00Z",
	})

	assert.Equal(t, database.SearchFlowToolcallsParams{
		FlowID: 7, Tool: "terminal", SubtaskID: 4, BeforeID: 90, MaxRows: 20,
		Since: sql.NullTime{Time: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		Word1: `%100\%%`, Word2: `%a\_b%`, Word3: "%x%", Word4: "%", Word5: "%",
	}, db.search)
}

func TestRecall_Search_ShowsExcerptsAroundTheMatches(t *testing.T) {
	output := strings.Repeat("noise ", 200) + "\x1b[32m3306/tcp open  MySQL\x1b[0m" + strings.Repeat(" noise", 200)
	db := &recallDB{calls: []database.Toolcall{recordedCall(12, output)}}

	got := recall(t, db, SearchToolCallsToolName, map[string]any{"query": "mysql"})

	assert.Contains(t, got, "#12 terminal finished subtask 4, 2026-03-01T10:00:00Z")
	assert.Contains(t, got, "3306/tcp open MySQL")
	assert.Contains(t, got, `args: {"input":"nmap -sV 10.0.0.5"}`)
	assert.NotContains(t, got, "\x1b")
	assert.Less(t, len(got), 900)
}

func TestRecall_Search_StaysBounded(t *testing.T) {
	db := &recallDB{}
	for id := range int64(20) {
		db.calls = append(db.calls, recordedCall(100-id, strings.Repeat("port open ", 2000)))
	}

	got := recall(t, db, SearchToolCallsToolName, map[string]any{"query": "open port", "limit": 20})

	assert.Less(t, len(got), 15*1024)
	assert.Contains(t, got, "before_id=")
}

func TestRecall_Read_PagesThroughOneCall(t *testing.T) {
	output := strings.Repeat("é", 10000) + "END"
	db := &recallDB{calls: []database.Toolcall{recordedCall(12, output)}}

	var read strings.Builder
	offset, pages := 0, 0
	for {
		got := recall(t, db, ReadToolCallToolName, map[string]any{"id": 12, "offset": offset, "limit": 4001})
		_, body, found := strings.Cut(got, "\n\n")
		require.True(t, found)
		// The first page begins with the arguments, which end in an empty line of their own.
		body, more, paged := strings.Cut(body, "\n\n[more: call again with offset=")
		read.WriteString(body)
		pages++
		if !paged || pages > 20 {
			break
		}
		_, err := fmt.Sscanf(more, "%d]", &offset)
		require.NoError(t, err)
	}

	assert.Equal(t, "Arguments:\n{\"input\":\"nmap -sV 10.0.0.5\"}\n\nOutput:\n"+output, read.String())
	assert.Greater(t, pages, 4)
}

func TestRecall_Read_RefusesACallOfAnotherFlow(t *testing.T) {
	other := recordedCall(12, "secret")
	other.FlowID = 8

	got := recall(t, &recallDB{calls: []database.Toolcall{other}}, ReadToolCallToolName, map[string]any{"id": 12})

	assert.Equal(t, "This flow has no tool call #12.", got)
}
