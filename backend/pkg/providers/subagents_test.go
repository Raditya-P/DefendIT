package providers

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/docker"
	"defendit/pkg/profiles"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"
	"defendit/pkg/providers/tester/mock"
	"defendit/pkg/templates"
	"defendit/pkg/tools"

	"github.com/moby/moby/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

// subagentsDB holds the rows one subtask with sub-agents touches.
type subagentsDB struct {
	database.Querier

	mx       sync.Mutex
	chains   map[int64]database.Msgchain
	nextID   int64
	running  int
	mostRun  int
	agentLog []string
	profiles []database.AgentProfile
}

func newSubagentsDB() *subagentsDB {
	worker := func(key string) database.AgentProfile {
		return database.AgentProfile{
			Key: key, Title: "Worker " + key, Description: "does one part", Role: "Work on your part.",
			Model: "pentester", Enabled: true, Subagents: []byte(`[]`),
			Tools: []byte(`["terminal","file","search_tool_calls","live_browser","run_subagents"]`),
		}
	}
	return &subagentsDB{chains: map[int64]database.Msgchain{}, profiles: []database.AgentProfile{worker("worker")}}
}

func (db *subagentsDB) GetFlow(context.Context, int64) (database.Flow, error) {
	return database.Flow{ID: 1}, nil
}

func (db *subagentsDB) GetTask(context.Context, int64) (database.Task, error) {
	return database.Task{ID: 7, FlowID: 1, Input: "test the shop"}, nil
}

func (db *subagentsDB) GetSubtask(context.Context, int64) (database.Subtask, error) {
	return database.Subtask{ID: 9, TaskID: 7, Title: "scan", Description: "scan the shop", Context: "the scope is shop.test"}, nil
}

func (db *subagentsDB) UpdateSubtaskResult(ctx context.Context, _ database.UpdateSubtaskResultParams) (database.Subtask, error) {
	return database.Subtask{ID: 9, TaskID: 7}, ctx.Err()
}

func (db *subagentsDB) GetUserAgentProfiles(context.Context, int64) ([]database.AgentProfile, error) {
	return db.profiles, nil
}

func (db *subagentsDB) GetUserAgentProfileStates(context.Context, int64) ([]database.AgentProfileState, error) {
	return nil, nil
}

func (db *subagentsDB) GetUserPluginProfiles(context.Context, int64) ([]database.GetUserPluginProfilesRow, error) {
	return nil, nil
}

func (db *subagentsDB) GetFlowPrimaryContainer(context.Context, int64) (database.Container, error) {
	return database.Container{ID: 3, LocalID: sql.NullString{String: "sandbox", Valid: true}}, nil
}

func (db *subagentsDB) GetFlowTaskTypeLastMsgChain(
	context.Context, database.GetFlowTaskTypeLastMsgChainParams,
) (database.Msgchain, error) {
	return database.Msgchain{}, sql.ErrNoRows
}

func (db *subagentsDB) SearchFlowToolcalls(ctx context.Context, _ database.SearchFlowToolcallsParams) ([]database.Toolcall, error) {
	return nil, ctx.Err()
}

func (db *subagentsDB) CreateMsgChain(ctx context.Context, arg database.CreateMsgChainParams) (database.Msgchain, error) {
	db.mx.Lock()
	defer db.mx.Unlock()
	db.nextID++
	chain := database.Msgchain{ID: db.nextID, Type: arg.Type, Chain: arg.Chain, TaskID: arg.TaskID, SubtaskID: arg.SubtaskID}
	db.chains[chain.ID] = chain
	if arg.Type == database.MsgchainTypeSubagent {
		db.running++
		db.mostRun = max(db.mostRun, db.running)
	}
	return chain, ctx.Err()
}

func (db *subagentsDB) GetMsgChain(_ context.Context, id int64) (database.Msgchain, error) {
	db.mx.Lock()
	defer db.mx.Unlock()
	chain, ok := db.chains[id]
	if !ok {
		return chain, sql.ErrNoRows
	}
	return chain, nil
}

func (db *subagentsDB) UpdateMsgChain(ctx context.Context, arg database.UpdateMsgChainParams) (database.Msgchain, error) {
	if err := ctx.Err(); err != nil {
		return database.Msgchain{}, err
	}
	db.mx.Lock()
	defer db.mx.Unlock()
	chain := db.chains[arg.ID]
	chain.Chain = arg.Chain
	db.chains[arg.ID] = chain
	return chain, nil
}

func (db *subagentsDB) UpdateMsgChainUsage(ctx context.Context, _ database.UpdateMsgChainUsageParams) (database.Msgchain, error) {
	return database.Msgchain{}, ctx.Err()
}

// subagentsLogs stands in for the logs of a flow, which several agents write at once.
type subagentsLogs struct {
	db *subagentsDB

	mx        sync.Mutex
	messages  []string
	terminal  []string
	toolCalls []string
	nextID    int64
}

func (l *subagentsLogs) add(list *[]string, entry string) int64 {
	l.mx.Lock()
	defer l.mx.Unlock()
	*list = append(*list, entry)
	l.nextID++
	return l.nextID
}

type subagentsMsgLog struct{ *subagentsLogs }

func (l subagentsMsgLog) PutMsg(
	ctx context.Context, _ database.MsglogType, _, _ *int64, _ int64, _, msg string,
) (int64, error) {
	return l.add(&l.messages, msg), ctx.Err()
}

func (l subagentsMsgLog) UpdateMsgResult(ctx context.Context, _, _ int64, _ string, _ database.MsglogResultFormat) error {
	return ctx.Err()
}

type subagentsTermLog struct{ *subagentsLogs }

func (l subagentsTermLog) PutMsg(
	ctx context.Context, _ database.TermlogType, msg string, _ int64, _, _ *int64,
) (int64, error) {
	return l.add(&l.terminal, msg), ctx.Err()
}

func (l subagentsTermLog) ContainerNotRunning(context.Context, int64, *int64, *int64) error {
	return nil
}
func (l subagentsTermLog) ContainerRunning(context.Context, int64, *int64, *int64) error { return nil }

type subagentsToolLog struct{ *subagentsLogs }

func (l subagentsToolLog) PutLog(
	ctx context.Context, _, name string, _ json.RawMessage, _, _ *int64,
) (int64, error) {
	return l.add(&l.toolCalls, name), ctx.Err()
}

func (l subagentsToolLog) UpdateLogSuccess(context.Context, int64, string, float64) error { return nil }
func (l subagentsToolLog) UpdateLogFailed(context.Context, int64, string, float64) error  { return nil }

type subagentsAgentLog struct{ db *subagentsDB }

func (l subagentsAgentLog) PutLog(
	ctx context.Context, initiator, executor database.MsgchainType, task, result string, _, _ *int64,
) (int64, error) {
	l.db.mx.Lock()
	defer l.db.mx.Unlock()
	if executor == database.MsgchainTypeSubagent {
		l.db.running--
		l.db.agentLog = append(l.db.agentLog, fmt.Sprintf("%s>%s|%s|%s", initiator, executor, task, result))
	}
	return 1, ctx.Err()
}

// subagentsSandbox answers every command at once.
type subagentsSandbox struct{ docker.DockerClient }

func (subagentsSandbox) IsContainerRunning(context.Context, string) (bool, error) { return true, nil }

func (subagentsSandbox) ContainerExecCreate(
	ctx context.Context, _ string, _ client.ExecCreateOptions,
) (client.ExecCreateResult, error) {
	return client.ExecCreateResult{ID: "exec"}, ctx.Err()
}

func (subagentsSandbox) ContainerExecAttach(
	context.Context, string, client.ExecAttachOptions,
) (client.HijackedResponse, error) {
	reader, writer := net.Pipe()
	go func() {
		_, _ = writer.Write([]byte("open ports: 80"))
		_ = writer.Close()
	}()
	return client.HijackedResponse{Conn: reader, Reader: bufio.NewReader(reader)}, nil
}

func (subagentsSandbox) ContainerExecInspect(context.Context, string) (client.ExecInspectResult, error) {
	return client.ExecInspectResult{}, nil
}

func (subagentsSandbox) CopyToContainer(
	ctx context.Context, _, _ string, content io.Reader, _ client.CopyToContainerOptions,
) error {
	_, _ = io.Copy(io.Discard, content)
	return ctx.Err()
}

// subagentsModel plays the agent of the subtask and every sub-agent it starts. An agent's step is
// the number of answers already in its chain.
type subagentsModel struct {
	atOnce int
	*mock.Provider

	assignments string
	// hold blocks every sub-agent until the context ends.
	hold bool

	mx       sync.Mutex
	waiting  int
	together chan struct{}
	inFlight int
	answers  []string
	offered  map[string][]string
}

func newSubagentsModel(assignments string) *subagentsModel {
	return &subagentsModel{atOnce: 2,
		Provider:    mock.NewProvider(provider.ProviderOpenAI, "openai", "gpt-5.6-sol"),
		assignments: assignments,
		together:    make(chan struct{}),
		offered:     map[string][]string{},
	}
}

func subagentsCall(name, arguments string) *llms.ContentResponse {
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{
		ID: "call_" + name, Type: "function", FunctionCall: &llms.FunctionCall{Name: name, Arguments: arguments},
	}}}}}
}

func (m *subagentsModel) CallWithTools(
	ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, offered []llms.Tool,
	_ streaming.Callback,
) (*llms.ContentResponse, error) {
	system := chain[0].Parts[0].(llms.TextContent).Text
	step := 0
	for _, message := range chain {
		if message.Role == llms.ChatMessageTypeAI {
			step++
		}
	}
	who := "main"
	if _, rest, found := strings.Cut(system, "# SUB-AGENT "); found {
		who, _, _ = strings.Cut(rest, "\n")
	}

	m.mx.Lock()
	if step == 0 {
		for _, tool := range offered {
			m.offered[who] = append(m.offered[who], tool.Function.Name)
		}
	}
	m.mx.Unlock()

	if who == "main" {
		if step == 0 {
			return subagentsCall(tools.RunSubagentsToolName,
				`{"agents":`+m.assignments+`,"message":"splitting"}`), nil
		}
		last := chain[len(chain)-1].Parts[0].(llms.ToolCallResponse)
		m.mx.Lock()
		m.answers = append(m.answers, last.Content)
		m.mx.Unlock()
		return subagentsCall(tools.FinalyToolName, `{"success":true,"result":"done","message":"done"}`), nil
	}

	if m.hold {
		m.mx.Lock()
		m.inFlight++
		if m.inFlight == 2 {
			close(m.together)
		}
		m.mx.Unlock()
		<-ctx.Done()
		m.mx.Lock()
		m.inFlight--
		m.mx.Unlock()
		return nil, ctx.Err()
	}

	// As many as the flow allows wait for each other, which only sub-agents that run at once can do.
	if step == 0 {
		m.mx.Lock()
		m.waiting++
		if m.waiting == m.atOnce {
			close(m.together)
		}
		m.mx.Unlock()
		select {
		case <-m.together:
		case <-time.After(10 * time.Second):
			return nil, fmt.Errorf("sub-agent %s ran alone", who)
		}
	}
	if who == "stuck" {
		return subagentsCall(tools.TerminalToolName,
			`{"input":"id","cwd":"/work","detach":false,"timeout":5,"message":"again"}`), nil
	}
	switch step {
	case 0:
		return subagentsCall(tools.TerminalToolName,
			`{"input":"nmap `+who+`","cwd":"/work","detach":false,"timeout":5,"message":"scanning"}`), nil
	case 1:
		return subagentsCall(tools.FileToolName,
			`{"action":"write_file","path":"/work/subagents/9/`+who+`/notes","content":"x","message":"noting"}`), nil
	case 2:
		return subagentsCall(tools.SearchToolCallsToolName, `{"query":"nmap","message":"looking"}`), nil
	default:
		return subagentsCall(tools.SubagentResultToolName,
			`{"success":true,"result":"`+who+` found port 80","message":"finished"}`), nil
	}
}

func newSubagentsFlow(t *testing.T, model *subagentsModel) (*flowProvider, *subagentsDB, *subagentsLogs, int64) {
	t.Helper()

	db := newSubagentsDB()
	cfg := &config.Config{AgentConcurrentSubagents: 2}
	logs := &subagentsLogs{db: db}
	executor, err := tools.NewFlowToolsExecutor(db, cfg, subagentsSandbox{}, nil, 1, 1)
	require.NoError(t, err)
	executor.SetMsgLogProvider(subagentsMsgLog{logs})
	executor.SetTermLogProvider(subagentsTermLog{logs})
	executor.SetToolCallLogProvider(subagentsToolLog{logs})

	fp := newFlowProvider()
	fp.flowID, fp.userID = 1, 1
	fp.db, fp.cfg, fp.executor, fp.Provider = db, cfg, executor, model
	fp.prompter = templates.NewDefaultPrompter()
	fp.msgLog = subagentsMsgLog{logs}
	fp.agentLog = subagentsAgentLog{db}

	blob, err := json.Marshal([]llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, "you run the subtask"),
		llms.TextParts(llms.ChatMessageTypeHuman, "scan the shop"),
	})
	require.NoError(t, err)
	chain, err := db.CreateMsgChain(context.Background(),
		database.CreateMsgChainParams{Type: database.MsgchainTypePrimaryAgent, Chain: blob})
	require.NoError(t, err)

	return fp, db, logs, chain.ID
}

const subagentsThree = `[
	{"name":"alpha","profile":"worker","task":"scan the web server"},
	{"name":"stuck","profile":"worker","task":"scan the mail server"},
	{"name":"gamma","profile":"worker","task":"scan the database"}]`

func TestSubagents_PerformAgentChain_RunsThemSideBySideAndReportsEachOne(t *testing.T) {
	for name, limit := range map[string]int{"two at a time": 2, "all three at once": 3} {
		t.Run(name, func(t *testing.T) {
			model := newSubagentsModel(subagentsThree)
			model.atOnce = limit
			fp, db, logs, chainID := newSubagentsFlow(t, model)
			fp.cfg.AgentConcurrentSubagents = limit

			result, err := fp.PerformAgentChain(context.Background(), 7, 9, chainID)

			require.NoError(t, err)
			assert.Equal(t, PerformResultDone, result)
			assert.Equal(t, limit, db.mostRun, "as many at a time as the flow allows")
			assert.Zero(t, db.running)

			require.Len(t, model.answers, 1)
			answer := model.answers[0]
			assert.Contains(t, answer, "2 of 3 sub-agents succeeded.")
			alpha := strings.Index(answer, "## alpha (worker): succeeded\n\nalpha found port 80")
			stuck := strings.Index(answer, "## stuck (worker): failed\n\n")
			gamma := strings.Index(answer, "## gamma (worker): succeeded\n\ngamma found port 80")
			require.True(t, alpha >= 0 && stuck > alpha && gamma > stuck, "sections in the order asked for: %s", answer)
			assert.Contains(t, answer[stuck:gamma], "repeated")

			assert.ElementsMatch(t,
				[]string{"subagent_result", "terminal", "file", "search_tool_calls"}, model.offered["alpha"],
				"no live browser, no further sub-agents, no end of the subtask")
			assert.Contains(t, model.offered["main"], "run_subagents")

			types := map[database.MsgchainType]int{}
			for _, chain := range db.chains {
				types[chain.Type]++
				assert.Equal(t, chain.Type == database.MsgchainTypeSubagent, chain.SubtaskID.Valid && chain.ID != chainID)
			}
			assert.Equal(t, 3, types[database.MsgchainTypeSubagent])

			require.Len(t, db.agentLog, 3)
			logged := strings.Join(db.agentLog, "\n")
			assert.Contains(t, logged, "primary_agent>subagent|**alpha** (Worker worker)\n\nscan the web server|alpha found port 80")
			assert.Contains(t, logged, "scan the mail server|**Failed:** ")

			terminal := strings.Join(logs.terminal, "")
			assert.Contains(t, terminal, "[alpha] /work $ ")
			assert.Contains(t, terminal, "[gamma] /work $ ")
			assert.Contains(t, logs.messages, "[alpha] scanning")
			assert.Contains(t, logs.messages, "splitting")
		})
	}
}

func TestSubagents_PerformAgentChain_StopsEverySubagentWithTheFlow(t *testing.T) {
	model := newSubagentsModel(subagentsThree)
	model.hold = true
	fp, db, _, chainID := newSubagentsFlow(t, model)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-model.together:
		case <-time.After(10 * time.Second):
		}
		cancel()
	}()

	_, err := fp.PerformAgentChain(ctx, 7, 9, chainID)

	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, model.inFlight, "a sub-agent outlived the call")
	assert.Zero(t, db.running)
	assert.Len(t, db.agentLog, 2, "the one that waited for a place never started")

	require.NoError(t, fp.EnsureChainConsistency(context.Background(), chainID))
	var chain []llms.MessageContent
	require.NoError(t, json.Unmarshal(db.chains[chainID].Chain, &chain))
	require.Greater(t, len(chain), 2)
	answered := chain[len(chain)-2].Parts[0].(llms.ToolCallResponse)
	assert.Equal(t, tools.RunSubagentsToolName, answered.Name)
	assert.Equal(t, "the call was not handled, please try again", answered.Content)
}

func TestSubagents_RunSubagentsHandler_StartsNothingForABadAssignment(t *testing.T) {
	fp, db, _, _ := newSubagentsFlow(t, newSubagentsModel("[]"))
	for _, tt := range []struct {
		name      string
		allowed   []string
		arguments string
		reason    string
	}{
		{name: "no agents", arguments: `{"agents":[]}`, reason: "give from 1 to 8 agents, not 0"},
		{name: "nine agents", arguments: `{"agents":[` + strings.Repeat(`{"name":"a","profile":"worker","task":"t"},`, 8) +
			`{"name":"b","profile":"worker","task":"t"}]}`, reason: "not 9"},
		{name: "a name with a space", arguments: `{"agents":[{"name":"a b","profile":"worker","task":"t"}]}`,
			reason: "lowercase letters, digits and hyphens"},
		{name: "a name used twice", arguments: `{"agents":[{"name":"a","profile":"worker","task":"t"},
			{"name":"a","profile":"worker","task":"u"}]}`, reason: "used twice"},
		{name: "an empty task", arguments: `{"agents":[{"name":"a","profile":"worker","task":" "}]}`,
			reason: "the task is empty"},
		{name: "an unknown profile", arguments: `{"agents":[{"name":"a","profile":"worker","task":"t"},
			{"name":"b","profile":"nobody","task":"t"}]}`, reason: "there is no agent profile with this key"},
		{name: "a profile the caller does not allow", allowed: []string{"recon"},
			arguments: `{"agents":[{"name":"a","profile":"worker","task":"t"}]}`,
			reason:    "your profile does not allow sub-agents with it. The profiles you can start are: recon."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handle := fp.runSubagentsHandler(7, 9, profiles.Profile{Subagents: tt.allowed})

			answer, err := handle(context.Background(), tools.RunSubagentsToolName, json.RawMessage(tt.arguments))

			require.NoError(t, err)
			assert.Contains(t, answer, "No sub-agent was started: ")
			assert.Contains(t, answer, tt.reason)
			assert.Empty(t, db.agentLog)
		})
	}
}

func TestSubagents_SubagentsConfig_IsAbsentWhenTheFlowRunsNone(t *testing.T) {
	fp, _, _, _ := newSubagentsFlow(t, newSubagentsModel("[]"))

	assert.Equal(t, 2, fp.subagentsConfig(context.Background(), 7, 9, profiles.Profile{}).Parallel)

	fp.cfg.AgentConcurrentSubagents = 0
	assert.Nil(t, fp.subagentsConfig(context.Background(), 7, 9, profiles.Profile{}))
}

func TestSubagents_FormatSubagents_CutsOnlyLongResultsAndStaysBelowTheSummarizedSize(t *testing.T) {
	long := strings.Repeat("é", 20000)
	outcomes := []subagentOutcome{{name: "short", profile: "p", success: true, result: "all of it"}}
	for i := range 7 {
		outcomes = append(outcomes, subagentOutcome{name: fmt.Sprintf("long-%d", i), profile: "p", result: long})
	}

	answer := formatSubagents(outcomes, "read the rest there")

	assert.Less(t, len(answer), 16*1024)
	assert.True(t, utf8.ValidString(answer))
	assert.Contains(t, answer, "## short (p): succeeded\n\nall of it\n")
	assert.Contains(t, answer, "## long-6 (p): did not reach its objective")
	assert.Equal(t, 7, strings.Count(answer, "of 40000 bytes; read the rest there]"))
	sections := strings.Split(answer, "\n## ")[2:]
	require.Len(t, sections, 7)
	lengths := make([]int, len(sections))
	for i, section := range sections {
		lengths[i] = strings.Count(section, "é")
	}
	assert.Greater(t, slices.Min(lengths), 700, "every long result gets a fair share: %v", lengths)
}

func TestSubagents_RestOfSubagentHint_NamesOnlyWhatTheCallerHas(t *testing.T) {
	assert.Contains(t, restOfSubagentHint([]string{"read_tool_call", "memorist"}), "read_tool_call reads it whole")
	assert.Contains(t, restOfSubagentHint([]string{"memorist"}), "the memorist can read")
	assert.Equal(t, "the whole text is in the agent log of the flow", restOfSubagentHint([]string{"terminal"}))
}
