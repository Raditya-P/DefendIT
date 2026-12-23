package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/integrity"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// integrityDB holds what a flow has stored; rows after a cursor are served like the database does.
type integrityDB struct {
	database.Querier

	messages   []database.GetFlowUserMessagesRow
	inputs     []database.GetFlowAssistantInputsRow
	calls      []database.GetFlowRawToolOutputsRow
	terminal   []string
	summarized []int64
}

func (q *integrityDB) GetFlowUserMessages(
	ctx context.Context, arg database.GetFlowUserMessagesParams,
) ([]database.GetFlowUserMessagesRow, error) {
	var rows []database.GetFlowUserMessagesRow
	for _, row := range q.messages {
		if row.ID > arg.AfterID {
			rows = append(rows, row)
		}
	}
	return rows, ctx.Err()
}

func (q *integrityDB) GetFlowAssistantInputs(
	ctx context.Context, _ database.GetFlowAssistantInputsParams,
) ([]database.GetFlowAssistantInputsRow, error) {
	return q.inputs, ctx.Err()
}

func (q *integrityDB) GetFlowRawToolOutputs(
	ctx context.Context, _ database.GetFlowRawToolOutputsParams,
) ([]database.GetFlowRawToolOutputsRow, error) {
	return q.calls, ctx.Err()
}

func (q *integrityDB) GetFlowTerminalOutputs(ctx context.Context, _ database.GetFlowTerminalOutputsParams) ([]string, error) {
	return q.terminal, ctx.Err()
}

func (q *integrityDB) MarkToolcallSummarized(ctx context.Context, id int64) error {
	q.summarized = append(q.summarized, id)
	return ctx.Err()
}

type integrityRig struct {
	ce   *customExecutor
	db   *integrityDB
	mlp  *executorMsgLog
	tclp *executorToolCallLog
	ran  []string
}

// newIntegrityRig is a flow whose user named 10.10.14.105, with tools that record what reached them.
func newIntegrityRig(t *testing.T, output string) *integrityRig {
	t.Helper()
	rig := &integrityRig{
		db: &integrityDB{messages: []database.GetFlowUserMessagesRow{
			{ID: 1, Message: "Test 10.10.14.105 and shop.acme-logistics.com"},
		}},
		mlp:  &executorMsgLog{},
		tclp: &executorToolCallLog{},
	}
	handler := func(_ context.Context, _ string, args json.RawMessage) (string, error) {
		rig.ran = append(rig.ran, string(args))
		return output, nil
	}
	rig.ce = &customExecutor{
		flowID:   7,
		db:       rig.db,
		mlp:      rig.mlp,
		tclp:     rig.tclp,
		replacer: identityReplacer{},
		guard:    &integrityGuard{db: rig.db, flows: integrity.NewRegistry(1)},
		handlers: map[string]ExecutorHandler{
			TerminalToolName:  handler,
			WebSearchToolName: handler,
			PentesterToolName: handler,
			FinalyToolName:    handler,
			BrowserToolName:   handler,

			BrowserReadToolName:       handler,
			BrowserActionToolName:     handler,
			BrowserBatchToolName:      handler,
			RecordAttackFactsToolName: handler,
		},
	}
	return rig
}

func (r *integrityRig) execute(t *testing.T, name string, args map[string]any) string {
	t.Helper()
	result, err := r.ce.Execute(t.Context(), 1, "call", name, name, "", mustJSON(args))
	require.NoError(t, err)
	return result
}

func command(input, message string) map[string]any {
	return map[string]any{"input": input, "message": message}
}

func TestIntegrity_Guard_Hold_StopsADamagedTargetUntilTheCallIsRepeated(t *testing.T) {
	rig := newIntegrityRig(t, "done")

	result := rig.execute(t, TerminalToolName, command("nmap 10.10.14.15", "Scan the host."))

	assert.Empty(t, rig.ran, "the command must not run")
	assert.Contains(t, result, "NOT run")
	assert.Contains(t, result, "`10.10.14.15`")
	assert.Contains(t, result, "`10.10.14.105`")
	assert.Equal(t, []string{result}, rig.tclp.failed)
	assert.Contains(t, rig.mlp.msg, "Not run: `10.10.14.15`")
	assert.Equal(t, result, rig.mlp.result, "the user sees why in the flow's messages")

	// The commentary differs, the call is the same.
	assert.Equal(t, "done", rig.execute(t, TerminalToolName, command("nmap 10.10.14.15", "It is another host.")))
	assert.Len(t, rig.ran, 1)
	assert.Equal(t, "done", rig.execute(t, TerminalToolName, command("ping 10.10.14.15", "Ping it.")))
	assert.Len(t, rig.ran, 2, "a confirmed value is not held again")
}

func TestIntegrity_Guard_Hold_ChecksWhereTheLiveBrowserGoes(t *testing.T) {
	for name, tc := range map[string]struct {
		tool string
		args string
		held bool
	}{
		"an address":              {BrowserReadToolName, `{"url":"http://10.10.14.15/","message":"m"}`, true},
		"an address in a batch":   {BrowserBatchToolName, `{"steps":[{"tool":"browser_state","what":"console"},{"tool":"browser_tab","action":"open","url":"http://10.10.14.15/"}]}`, true},
		"a script":                {BrowserActionToolName, `{"action":"evaluate","script":"fetch('http://10.10.14.15/')"}`, true},
		"the right address":       {BrowserReadToolName, `{"url":"http://10.10.14.105/"}`, false},
		"what is typed in a page": {BrowserActionToolName, `{"action":"fill","ref":"e1","value":"10.10.14.15"}`, false},
		"a fact about the target": {RecordAttackFactsToolName, `{"entities":[{"kind":"host","host":"10.10.14.15"}]}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newIntegrityRig(t, "done")

			result, err := rig.ce.Execute(t.Context(), 1, "call", tc.tool, tc.tool, "", json.RawMessage(tc.args))

			require.NoError(t, err)
			if tc.held {
				assert.Empty(t, rig.ran)
				assert.Contains(t, result, "`10.10.14.105`")
			} else {
				assert.Equal(t, []string{tc.args}, rig.ran)
			}
		})
	}
}

func TestIntegrity_Guard_Learn_KnowsWhatThePageOfTheLiveBrowserShowed(t *testing.T) {
	rig := newIntegrityRig(t, "Backend at 192.168.77.140")

	rig.execute(t, BrowserReadToolName, map[string]any{"url": "http://10.10.14.105/"})

	assert.Contains(t, rig.execute(t, TerminalToolName, command("nmap 192.168.77.14", "Scan.")), "`192.168.77.140`")
}

func TestIntegrity_Guard_Hold_RunsAnUndamagedCall(t *testing.T) {
	rig := newIntegrityRig(t, "done")

	assert.Equal(t, "done", rig.execute(t, TerminalToolName, command("nmap 10.10.14.105", "Scan.")))
	assert.Equal(t, "done", rig.execute(t, WebSearchToolName, map[string]any{"query": "10.10.14.15"}))
	assert.Len(t, rig.ran, 2)
}

func TestIntegrity_Guard_Learn_KnowsWhatAToolPrinted(t *testing.T) {
	rig := newIntegrityRig(t, "Host 192.168.77.140 is up")

	rig.execute(t, TerminalToolName, command("arp-scan -l", "Find hosts."))
	result := rig.execute(t, TerminalToolName, command("nmap 192.168.77.14", "Scan it."))

	assert.Contains(t, result, "`192.168.77.140`")
}

func TestIntegrity_Guard_Learn_TakesNothingFromASearchToOfferAsRight(t *testing.T) {
	rig := newIntegrityRig(t, "An article about 172.20.30.140")

	rig.execute(t, WebSearchToolName, map[string]any{"query": "proxy"})
	rig.execute(t, TerminalToolName, command("nmap 172.20.30.14", "Scan it."))

	assert.Len(t, rig.ran, 2, "a search result never makes another value doubtful")
}

func TestIntegrity_Guard_Annotate_AddsANoteToWhatIsHandedOver(t *testing.T) {
	rig := newIntegrityRig(t, "Exploited 10.10.14.150")

	result := rig.execute(t, PentesterToolName, map[string]any{"question": "Attack 10.10.14.15", "message": "Go."})

	require.Len(t, rig.ran, 1, "a hand-over is never refused")
	var handed struct{ Question string }
	require.NoError(t, json.Unmarshal([]byte(rig.ran[0]), &handed))
	assert.True(t, strings.HasPrefix(handed.Question, "Attack 10.10.14.15\n\n[Data integrity note"))
	assert.Contains(t, handed.Question, "`10.10.14.105`")
	assert.True(t, strings.HasPrefix(result, "Exploited 10.10.14.150\n\n[Data integrity note"))
	assert.Contains(t, result, "`10.10.14.105`")
}

func TestIntegrity_Guard_Annotate_AddsANoteToASubtaskResult(t *testing.T) {
	rig := newIntegrityRig(t, "ok")

	rig.execute(t, FinalyToolName, map[string]any{"success": true, "result": "shop.acme-logistic.com is open"})

	require.Len(t, rig.ran, 1)
	var done struct{ Result string }
	require.NoError(t, json.Unmarshal([]byte(rig.ran[0]), &done))
	assert.Contains(t, done.Result, "[Data integrity note")
	assert.Contains(t, done.Result, "`shop.acme-logistics.com`")
}

func TestIntegrity_Guard_Memory_ReadsTheStoredRecordsAfterARestart(t *testing.T) {
	rig := newIntegrityRig(t, "done")
	rig.db.messages = nil
	rig.db.terminal = []string{"\x1b[32mhost 192.168.50.140 up\x1b[0m"}
	rig.db.calls = []database.GetFlowRawToolOutputsRow{{
		Args:   mustJSON(map[string]any{"url": "http://intranet.acme-logistics.com"}),
		Result: "link: http://vault.acme-logistics.com",
	}}
	rig.db.inputs = []database.GetFlowAssistantInputsRow{{ID: 3, Message: "also 172.16.40.140"}}

	for _, wrong := range []string{"192.168.50.14", "172.16.40.14", "valut.acme-logistics.com"} {
		assert.Contains(t, rig.execute(t, TerminalToolName, command("nmap "+wrong, "Scan.")), "NOT run", wrong)
	}
	assert.Empty(t, rig.ran)
}

func TestExecutor_Execute_MarksASummarizedResult(t *testing.T) {
	rig := newIntegrityRig(t, strings.Repeat("x", DefaultResultSizeLimit*3))
	rig.ce.summarizer = func(context.Context, string) (string, error) { return "short", nil }

	rig.execute(t, BrowserToolName, map[string]any{"url": "http://10.10.14.105", "action": "markdown"})

	assert.Equal(t, []int64{1}, rig.db.summarized)
}

func TestIntegrity_ArgumentText_LeavesOutTheCommentary(t *testing.T) {
	got := argumentText(mustJSON(map[string]any{"b": []any{"two", 3}, "a": "one\nline", "message": "no"}))

	assert.Equal(t, "one\nline\ntwo\n", got)
}
