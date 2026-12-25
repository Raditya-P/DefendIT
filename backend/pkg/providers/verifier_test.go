package providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"defendit/pkg/database"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"
	"defendit/pkg/providers/tester/mock"
	"defendit/pkg/schema"
	"defendit/pkg/templates"
	"defendit/pkg/tools"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type verifierDB struct {
	database.Querier

	off      bool
	budget   int32
	used     float64
	findings []database.Finding

	primary json.RawMessage
	checks  []database.Msgchain
	stored  []string
}

func (db *verifierDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	return database.Flow{
		ID:                id,
		VerifyResults:     sql.NullBool{Bool: !db.off, Valid: true},
		TimeBudgetSeconds: sql.NullInt32{Int32: db.budget, Valid: db.budget > 0},
	}, ctx.Err()
}

func (db *verifierDB) GetTask(ctx context.Context, id int64) (database.Task, error) {
	return database.Task{ID: id, Input: "E2E the shop", WorkSeconds: db.used}, ctx.Err()
}

func (db *verifierDB) GetSubtask(ctx context.Context, id int64) (database.Subtask, error) {
	return database.Subtask{ID: id, TaskID: 7, Title: "Scan", Description: "Find the open ports"}, ctx.Err()
}

func (db *verifierDB) GetFlowTasks(ctx context.Context, _ int64) ([]database.Task, error) {
	return []database.Task{{ID: 7, Input: "E2E the shop"}}, ctx.Err()
}

func (db *verifierDB) GetFlowSubtasks(ctx context.Context, _ int64) ([]database.Subtask, error) {
	return []database.Subtask{{ID: 11, TaskID: 7}}, ctx.Err()
}

func (db *verifierDB) GetFlowTaskTypeLastMsgChain(context.Context, database.GetFlowTaskTypeLastMsgChainParams) (database.Msgchain, error) {
	return database.Msgchain{}, sql.ErrNoRows
}

func (db *verifierDB) GetMsgChain(ctx context.Context, _ int64) (database.Msgchain, error) {
	return database.Msgchain{ID: 1, Chain: db.primary}, ctx.Err()
}

func (db *verifierDB) UpdateMsgChain(ctx context.Context, arg database.UpdateMsgChainParams) (database.Msgchain, error) {
	if err := ctx.Err(); err != nil {
		return database.Msgchain{}, err
	}
	if arg.ID == 1 {
		db.primary = arg.Chain
	} else {
		db.checks[arg.ID-2].Chain = arg.Chain
	}
	return database.Msgchain{}, nil
}

func (db *verifierDB) UpdateMsgChainUsage(ctx context.Context, _ database.UpdateMsgChainUsageParams) (database.Msgchain, error) {
	return database.Msgchain{}, ctx.Err()
}

func (db *verifierDB) CreateMsgChain(ctx context.Context, arg database.CreateMsgChainParams) (database.Msgchain, error) {
	if arg.Type != database.MsgchainTypeVerifier {
		return database.Msgchain{}, fmt.Errorf("unexpected chain of type %s", arg.Type)
	}
	chain := database.Msgchain{ID: int64(len(db.checks) + 2), Type: arg.Type, Chain: arg.Chain}
	db.checks = append(db.checks, chain)
	return chain, ctx.Err()
}

func (db *verifierDB) GetSubtaskTypeMsgChains(
	ctx context.Context, _ database.GetSubtaskTypeMsgChainsParams,
) ([]database.Msgchain, error) {
	newestFirst := slices.Clone(db.checks)
	slices.Reverse(newestFirst)
	return newestFirst, ctx.Err()
}

func (db *verifierDB) GetFlowFindings(ctx context.Context, _ int64) ([]database.Finding, error) {
	return db.findings, ctx.Err()
}

func (db *verifierDB) UpdateSubtaskResult(
	ctx context.Context, arg database.UpdateSubtaskResultParams,
) (database.Subtask, error) {
	if err := ctx.Err(); err != nil {
		return database.Subtask{}, err
	}
	db.stored = append(db.stored, arg.Result)
	return database.Subtask{ID: arg.ID}, nil
}

type verifierLogs struct {
	tools.MsgLogProvider
	tools.AgentLogProvider

	checks []string
	agents []string
}

func (l *verifierLogs) PutMsg(
	ctx context.Context, msgType database.MsglogType, _, _ *int64, _ int64, _, msg string,
) (int64, error) {
	if msgType == database.MsglogTypeAdvice {
		l.checks = append(l.checks, msg)
	}
	return 1, ctx.Err()
}

func (l *verifierLogs) UpdateMsgResult(context.Context, int64, int64, string, database.MsglogResultFormat) error {
	return nil
}

func (l *verifierLogs) PutLog(
	ctx context.Context, initiator, executor database.MsgchainType, _, result string, _, _ *int64,
) (int64, error) {
	l.agents = append(l.agents, fmt.Sprintf("%s>%s: %s", initiator, executor, result))
	return 1, ctx.Err()
}

// verifierTools hands out executors that hold only the barrier of each agent and a tool that does nothing.
type verifierTools struct {
	tools.FlowToolsExecutor
}

func (verifierTools) GetPrimaryExecutor(cfg tools.PrimaryExecutorConfig) (tools.ContextToolsExecutor, error) {
	return barrierOnly{name: tools.FinalyToolName, handler: cfg.Barrier}, nil
}

func (verifierTools) GetVerifierExecutor(cfg tools.VerifierExecutorConfig) (tools.ContextToolsExecutor, error) {
	return barrierOnly{name: tools.VerificationResultToolName, handler: cfg.Result}, nil
}

type barrierOnly struct {
	tools.ContextToolsExecutor

	name    string
	handler tools.ExecutorHandler
}

func (e barrierOnly) Tools() []llms.Tool {
	return []llms.Tool{{Type: "function", Function: &llms.FunctionDefinition{Name: e.name}}}
}

func (e barrierOnly) IsBarrierFunction(name string) bool { return name == e.name }
func (e barrierOnly) IsFunctionExists(name string) bool  { return name == e.name }
func (e barrierOnly) GetBarrierToolNames() []string      { return []string{e.name} }
func (e barrierOnly) GetBarrierTools() []tools.FunctionInfo {
	return nil
}
func (e barrierOnly) GetToolSchema(string) (*schema.Schema, error) { return nil, errPerformerNoSchema }

func (e barrierOnly) Execute(
	ctx context.Context, _ int64, _, name, _, _ string, args json.RawMessage,
) (string, error) {
	if name != e.name {
		return "looked", nil
	}
	result, err := e.handler(ctx, name, args)
	var unfinished *tools.Unfinished
	if errors.As(err, &unfinished) {
		return unfinished.Answer, err
	}
	return result, err
}

// verifierModel plays both agents. The agent of the subtask takes its moves in order: a move is
// "look" or the result it claims; "give up" claims a failure, "claim twice" sends two results at once.
type verifierModel struct {
	*mock.Provider

	moves    []string
	verdicts []any // the arguments of verification_result, or an error of the model

	told     string   // the system prompt of the last check
	asked    []string // what each check was asked
	answered []string // what the agent read back from its done calls
	calls    int
}

func (m *verifierModel) CallWithTools(
	ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, offered []llms.Tool,
	_ streaming.Callback,
) (*llms.ContentResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.calls++
	call := func(name, args string) (*llms.ContentResponse, error) {
		return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{
			ID: fmt.Sprint("call_", m.calls), Type: "function",
			FunctionCall: &llms.FunctionCall{Name: name, Arguments: args},
		}}}}}, nil
	}

	if offered[0].Function.Name == tools.VerificationResultToolName {
		m.told = chain[0].Parts[0].(llms.TextContent).Text
		m.asked = append(m.asked, chain[1].Parts[0].(llms.TextContent).Text)
		next := m.verdicts[0]
		m.verdicts = m.verdicts[1:]
		switch verdict := next.(type) {
		case error:
			return nil, verdict
		case func():
			verdict()
			return nil, context.Canceled
		}
		return call(tools.VerificationResultToolName, next.(string))
	}

	if last := chain[len(chain)-1]; last.Role == llms.ChatMessageTypeTool {
		if response := last.Parts[0].(llms.ToolCallResponse); response.Name == tools.FinalyToolName {
			m.answered = append(m.answered, response.Content)
		}
	}
	move := m.moves[0]
	m.moves = m.moves[1:]
	switch move {
	case "look":
		return call("terminal", fmt.Sprintf(`{"input":"%d"}`, m.calls))
	case "give up":
		return call(tools.FinalyToolName, `{"success":false,"result":"could not","message":"m"}`)
	case "claim twice":
		answer, err := call(tools.FinalyToolName, `{"success":true,"result":"All shut","message":"m"}`)
		again, _ := call(tools.FinalyToolName, `{"success":true,"result":"Shut again","message":"m"}`)
		again.Choices[0].ToolCalls[0].ID += "_again"
		answer.Choices[0].ToolCalls = append(answer.Choices[0].ToolCalls, again.Choices[0].ToolCalls...)
		return answer, err
	}
	return call(tools.FinalyToolName, fmt.Sprintf(`{"success":true,"result":%q,"message":"m"}`, move))
}

const (
	accepted = `{"accepted":true,"summary":"The record shows it.","message":"m"}`
	refused  = `{"accepted":false,"summary":"Not shown.","problems":["No scan was run."],"message":"m"}`
)

func runSubtask(t *testing.T, ctx context.Context, db *verifierDB, model *verifierModel) (PerformResult, *verifierLogs, error) {
	t.Helper()
	logs := &verifierLogs{}
	fp := newFlowProvider()
	fp.db, fp.flowID, fp.msgLog, fp.agentLog = db, 1, logs, logs
	fp.executor = verifierTools{}
	model.Provider = mock.NewProvider(provider.ProviderCustom, "custom", "m")
	fp.Provider = model
	fp.prompter = templates.NewDefaultPrompter()
	if db.primary == nil {
		blob, err := json.Marshal([]llms.MessageContent{
			llms.TextParts(llms.ChatMessageTypeSystem, "you are a tester"),
			llms.TextParts(llms.ChatMessageTypeHuman, "Find the open ports"),
		})
		require.NoError(t, err)
		db.primary = blob
	}

	result, err := fp.PerformAgentChain(ctx, 7, 11, 1)
	return result, logs, err
}

func TestVerifier_PerformAgentChain_StoresAResultOnlyAsTheCheckAllows(t *testing.T) {
	down := errors.New("model is down")
	for name, tc := range map[string]struct {
		db       verifierDB
		moves    []string
		verdicts []any

		want       PerformResult
		wantStored string
		wantChecks int
		wantSaid   []string
	}{
		"the flow does not ask for checks": {
			db: verifierDB{off: true}, moves: []string{"Port 22 is open"},
			want: PerformResultDone, wantStored: "Port 22 is open",
		},
		"a failure is not checked": {
			moves: []string{"give up"}, want: PerformResultError, wantStored: "could not",
		},
		"accepted": {
			moves: []string{"Port 22 is open"}, verdicts: []any{accepted},
			want: PerformResultDone, wantStored: "Port 22 is open", wantChecks: 1,
			wantSaid: []string{"**Result check: accepted.** The record shows it."},
		},
		"sent back and then accepted": {
			moves: []string{"All ports are shut", "look", "Port 22 is open"}, verdicts: []any{refused, accepted},
			want: PerformResultDone, wantStored: "Port 22 is open", wantChecks: 2,
			wantSaid: []string{
				"**Result check: sent back to the agent.** Not shown.\n\n- No scan was run.",
				"**Result check: accepted.** The record shows it.",
			},
		},
		"refused twice": {
			moves: []string{"All ports are shut", "Still shut"}, verdicts: []any{refused, refused},
			want: PerformResultDone, wantChecks: 2,
			wantStored: "Still shut\n\n---\n\n**Note: the result check did not confirm this result.** " +
				"The check found: Not shown.\n\n- No scan was run.",
			wantSaid: []string{
				"**Result check: sent back to the agent.** Not shown.\n\n- No scan was run.",
				"**Result check: not confirmed.** Not shown.\n\n- No scan was run.\n\nThe result is kept with a note.",
			},
		},
		"two results in one answer use up one check": {
			moves: []string{"claim twice", "Port 22 is open"}, verdicts: []any{refused, accepted},
			want: PerformResultDone, wantStored: "Port 22 is open", wantChecks: 2,
			wantSaid: []string{
				"**Result check: sent back to the agent.** Not shown.\n\n- No scan was run.",
				"**Result check: accepted.** The record shows it.",
			},
		},
		"a model that fails lets the result count": {
			moves: []string{"Port 22 is open"}, verdicts: []any{down, down, down, down, down, down, down, down},
			want: PerformResultDone, wantStored: "Port 22 is open", wantChecks: 1,
			wantSaid: []string{"**Result check: not done.** The result counts as it is, because the check failed."},
		},
		"the time of the task is used up": {
			db: verifierDB{budget: 100, used: 100}, moves: []string{"Port 22 is open"},
			want: PerformResultDone, wantStored: "Port 22 is open",
			wantSaid: []string{
				"**Result check: not done.** The result counts as it is, because the time budget of the task is used up.",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.wantChecks == 1 && len(tc.verdicts) > 1 {
				t.Parallel() // the retries of a failing model wait between attempts
			}
			db := tc.db
			model := &verifierModel{moves: tc.moves, verdicts: tc.verdicts}

			result, logs, err := runSubtask(t, t.Context(), &db, model)

			require.NoError(t, err)
			assert.Equal(t, tc.want, result)
			assert.Equal(t, []string{tc.wantStored}, db.stored)
			assert.Len(t, db.checks, tc.wantChecks)
			assert.Equal(t, tc.wantSaid, logs.checks)
			assert.Empty(t, model.moves)
		})
	}
}

func TestVerifier_PerformAgentChain_TellsTheAgentAndTheNextCheckWhatWasMissing(t *testing.T) {
	db := &verifierDB{findings: []database.Finding{
		{ID: 4, Title: "Open proxy", SubtaskID: sql.NullInt64{Int64: 11, Valid: true}},
		{ID: 5, Title: "Of another subtask", SubtaskID: sql.NullInt64{Int64: 12, Valid: true}},
	}}
	model := &verifierModel{moves: []string{"All ports are shut", "Port 22 is open"}, verdicts: []any{refused, accepted}}

	_, logs, err := runSubtask(t, t.Context(), db, model)

	require.NoError(t, err)
	require.Len(t, model.answered, 1)
	assert.Contains(t, model.answered[0], "not finished")
	assert.Contains(t, model.answered[0], "- No scan was run.")
	require.Len(t, model.asked, 2)
	assert.Contains(t, model.asked[0], "Find the open ports")
	assert.Contains(t, model.asked[0], "All ports are shut")
	assert.Contains(t, model.asked[0], "Open proxy")
	assert.NotContains(t, model.asked[0], "Of another subtask")
	assert.NotContains(t, model.asked[0], "No scan was run.")
	assert.Contains(t, model.asked[1], "No scan was run.")
	assert.Contains(t, model.told, "call `recheck_finding` for it before you give a verdict")
	assert.NotContains(t, model.told, "<no value>")
	assert.Equal(t, []string{
		"primary_agent>verifier: Not accepted. Not shown.\n\n- No scan was run.",
		"primary_agent>verifier: Accepted. The record shows it.",
	}, logs.agents)
}

func TestVerifier_PerformAgentChain_GivesAnAgentThatWasSentBackRoomToRepair(t *testing.T) {
	db := &verifierDB{}
	model := &verifierModel{
		moves:    []string{"All ports are shut", "look", "look", "look", "look", "look", "Port 22 is open"},
		verdicts: []any{refused, accepted},
	}
	logs := &verifierLogs{}
	fp := newFlowProvider()
	fp.db, fp.flowID, fp.msgLog, fp.executor, fp.maxGACallsLimit = db, 1, logs, verifierTools{}, 6
	model.Provider = mock.NewProvider(provider.ProviderCustom, "custom", "m")
	fp.Provider, fp.prompter = model, templates.NewDefaultPrompter()
	db.primary = json.RawMessage(`[{"role":"system","parts":[{"type":"text","text":"s"}]},` +
		`{"role":"human","parts":[{"type":"text","text":"h"}]}]`)

	result, err := fp.PerformAgentChain(t.Context(), 7, 11, 1)

	require.NoError(t, err)
	assert.Equal(t, PerformResultDone, result)
	assert.Equal(t, []string{"Port 22 is open"}, db.stored)
}

func TestVerifier_PerformAgentChain_DoesNotStoreTheResultOfACancelledRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	db := &verifierDB{}
	model := &verifierModel{moves: []string{"Port 22 is open"}, verdicts: []any{func() { cancel() }}}

	_, logs, err := runSubtask(t, ctx, db, model)

	assert.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, db.stored)
	assert.Empty(t, logs.checks)
}

func TestVerifier_PerformAgentChain_DoesNotStartOverAfterARestart(t *testing.T) {
	stored := func(verdict string) database.Msgchain {
		blob, err := json.Marshal([]llms.MessageContent{{Role: llms.ChatMessageTypeAI, Parts: []llms.ContentPart{
			llms.ToolCall{ID: "c", Type: "function", FunctionCall: &llms.FunctionCall{
				Name: tools.VerificationResultToolName, Arguments: verdict,
			}},
		}}})
		require.NoError(t, err)
		return database.Msgchain{Type: database.MsgchainTypeVerifier, Chain: blob}
	}
	interrupted := database.Msgchain{Type: database.MsgchainTypeVerifier, Chain: json.RawMessage(`[]`)}

	for name, tc := range map[string]struct {
		checks   []database.Msgchain
		wantNote bool
	}{
		"after a refusal and an interrupted check": {checks: []database.Msgchain{stored(refused), interrupted}, wantNote: true},
		"after an acceptance":                      {checks: []database.Msgchain{stored(refused), stored(accepted)}},
		"after two interrupted checks":             {checks: []database.Msgchain{interrupted, interrupted}},
	} {
		t.Run(name, func(t *testing.T) {
			db := &verifierDB{checks: tc.checks}

			_, logs, err := runSubtask(t, t.Context(), db, &verifierModel{moves: []string{"Port 22 is open"}})

			require.NoError(t, err)
			require.Len(t, db.stored, 1)
			assert.Equal(t, tc.wantNote, strings.Contains(db.stored[0],
				"did not confirm this result.** The last check, made before this version of the result, found: Not shown."))
			assert.Equal(t, []string{"**Result check: not done.** The result counts as it is, " +
				"because it has been checked as often as it may be."}, logs.checks)
		})
	}
}

func TestVerifier_Shorten_CutsAtACharacterAndSaysSo(t *testing.T) {
	assert.Equal(t, "ыы", shorten("ыы", 4))
	cut := shorten("ыыы", 5)
	assert.Equal(t, "ыы\n\n[...truncated]", cut)
	assert.True(t, utf8.ValidString(cut))
}
