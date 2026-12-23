//go:build postgres

package database_test

import (
	"database/sql"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecall_SearchFlowToolcalls_MatchesEveryWordWithinOneFlow(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	userID := seedUser(t, db)
	flowID, otherID := seedFlow(t, db, userID, time.Now()), seedFlow(t, db, userID, time.Now())
	_, err := db.ExecContext(t.Context(), `INSERT INTO toolcalls (call_id, status, name, args, result, flow_id, duration_seconds, created_at) VALUES
	      ('1', 'finished', 'terminal', '{"input":"nmap 10.0.0.5"}', '3306/tcp open MySQL', $1, 90, '2026-03-01T10:00:00Z'),
	      ('2', 'finished', 'browser', '{"url":"http://10.0.0.5"}', 'open redirect 100% sure', $1, 45, '2026-03-02T10:00:00Z'),
	      ('3', 'finished', 'search_tool_calls', '{"query":"mysql"}', 'open MySQL', $1, 1, '2026-03-03T10:00:00Z'),
	      ('4', 'finished', 'terminal', '{"input":"nmap 10.0.0.5"}', 'open MySQL', $2, 500, '2026-03-04T10:00:00Z')`,
		flowID, otherID)
	require.NoError(t, err)

	search := func(params database.SearchFlowToolcallsParams) []string {
		t.Helper()
		params.FlowID, params.MaxRows = flowID, 10
		for _, word := range []*string{&params.Word1, &params.Word2, &params.Word3, &params.Word4, &params.Word5} {
			if *word == "" {
				*word = "%"
			}
		}
		calls, err := q.SearchFlowToolcalls(t.Context(), params)
		require.NoError(t, err)
		var ids []string
		for _, call := range calls {
			ids = append(ids, call.CallID)
		}
		return ids
	}

	assert.Equal(t, []string{"2", "1"}, search(database.SearchFlowToolcallsParams{Word1: "%OPEN%"}))
	assert.Equal(t, []string{"1"}, search(database.SearchFlowToolcallsParams{Word1: "%open%", Word2: "%nmap%"}))
	assert.Equal(t, []string{"2"}, search(database.SearchFlowToolcallsParams{Word1: `%100\%%`}))
	assert.Equal(t, []string{"2"}, search(database.SearchFlowToolcallsParams{Tool: "browser"}))
	assert.Equal(t, []string{"1"}, search(database.SearchFlowToolcallsParams{
		Until: sql.NullTime{Time: time.Date(2026, 3, 1, 23, 0, 0, 0, time.UTC), Valid: true},
	}))

	longest, err := q.GetFlowLongestToolcalls(t.Context(), database.GetFlowLongestToolcallsParams{
		FlowID: flowID, MinSeconds: 30, MaxRows: 10,
	})
	require.NoError(t, err)
	require.Len(t, longest, 2)
	assert.Equal(t, []string{"1", "2"}, []string{longest[0].CallID, longest[1].CallID})
}

func TestRecall_GetFlowRawToolOutputs_LeavesOutSummariesAndAgents(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	_, err := db.ExecContext(t.Context(), `INSERT INTO toolcalls (call_id, status, name, args, result, flow_id) VALUES
	      ('1', 'finished', 'file', '{"action":"read_file","path":"/work/a"}', 'raw file', $1),
	      ('2', 'finished', 'browser', '{}', 'summary', $1),
	      ('3', 'finished', 'mcp__burp__scan', '{}', 'raw mcp', $1),
	      ('4', 'finished', 'pentester', '{}', 'model text', $1),
	      ('5', 'failed', 'file', '{"action":"write_file","path":"/work/b"}', 'held', $1),
	      ('6', 'finished', 'file', '{"action":"write_file","path":"/work/c"}', 'ok', $1),
	      ('7', 'finished', 'browser_read', '{}', 'raw page', $1)`, flowID)
	require.NoError(t, err)
	var summarized int64
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT id FROM toolcalls WHERE call_id = '2' AND flow_id = $1`, flowID).Scan(&summarized))
	require.NoError(t, q.MarkToolcallSummarized(t.Context(), summarized))

	outputs, err := q.GetFlowRawToolOutputs(t.Context(), database.GetFlowRawToolOutputsParams{FlowID: flowID, MaxRows: 10})
	require.NoError(t, err)
	var results []string
	for _, output := range outputs {
		results = append(results, output.Result)
	}
	assert.Equal(t, []string{"raw page", "ok", "raw mcp", "raw file"}, results)

	files, err := q.GetFlowWrittenFiles(t.Context(), database.GetFlowWrittenFilesParams{FlowID: flowID, MaxRows: 10})
	require.NoError(t, err)
	assert.Equal(t, []string{"/work/c"}, files)
}

func TestRecall_GetFlowUserMessages_ReadsOnlyWhatTheUserWroteAfterTheCursor(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	_, err := db.ExecContext(t.Context(), `INSERT INTO msglogs (type, message, flow_id) VALUES
	      ('input', 'first', $1), ('thoughts', 'model', $1), ('input', 'second', $1)`, flowID)
	require.NoError(t, err)

	all, err := q.GetFlowUserMessages(t.Context(), database.GetFlowUserMessagesParams{FlowID: flowID})
	require.NoError(t, err)
	require.Len(t, all, 2)
	rest, err := q.GetFlowUserMessages(t.Context(), database.GetFlowUserMessagesParams{FlowID: flowID, AfterID: all[0].ID})
	require.NoError(t, err)

	assert.Equal(t, []database.GetFlowUserMessagesRow{all[1]}, rest)
	assert.Equal(t, "second", all[1].Message)
}
