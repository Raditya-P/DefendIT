package providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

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

type presetProvider struct {
	provider.Provider
}

func (p presetProvider) Model(opt pconfig.ProviderOptionsType) string {
	return "model-of-" + string(opt)
}

type profileDB struct {
	database.Querier

	subtask  database.Subtask
	own      []database.AgentProfile
	stored   map[int64]json.RawMessage
	chains   []database.CreateMsgChainParams
	resets   []database.UpdateSubtaskProfileParams
	storeErr error
}

func (db *profileDB) GetSubtask(context.Context, int64) (database.Subtask, error) {
	return db.subtask, nil
}

func (db *profileDB) GetSubtaskProfile(_ context.Context, id int64) (database.SubtaskProfile, error) {
	content, ok := db.stored[id]
	switch {
	case db.storeErr != nil:
		return database.SubtaskProfile{}, db.storeErr
	case !ok:
		return database.SubtaskProfile{}, sql.ErrNoRows
	}
	return database.SubtaskProfile{SubtaskID: id, Content: content}, nil
}

func (db *profileDB) CreateSubtaskProfile(ctx context.Context, arg database.CreateSubtaskProfileParams) error {
	db.stored[arg.SubtaskID] = arg.Content
	return ctx.Err()
}

func (db *profileDB) UpdateSubtaskProfile(ctx context.Context, arg database.UpdateSubtaskProfileParams) (database.Subtask, error) {
	db.resets = append(db.resets, arg)
	return db.subtask, ctx.Err()
}

func (db *profileDB) GetUserAgentProfiles(context.Context, int64) ([]database.AgentProfile, error) {
	return db.own, nil
}

func (db *profileDB) GetUserAgentProfileStates(context.Context, int64) ([]database.AgentProfileState, error) {
	return nil, nil
}

func (db *profileDB) GetUserPluginProfiles(context.Context, int64) ([]database.GetUserPluginProfilesRow, error) {
	return nil, nil
}

func (db *profileDB) GetFlowTasks(context.Context, int64) ([]database.Task, error) {
	return []database.Task{{ID: 7, FlowID: 1, Input: "test the shop"}}, nil
}

func (db *profileDB) GetFlowSubtasks(context.Context, int64) ([]database.Subtask, error) {
	return []database.Subtask{db.subtask}, nil
}

func (db *profileDB) GetFlowTaskTypeLastMsgChain(context.Context, database.GetFlowTaskTypeLastMsgChainParams) (database.Msgchain, error) {
	return database.Msgchain{}, sql.ErrNoRows
}

func (db *profileDB) UpdateSubtaskContext(context.Context, database.UpdateSubtaskContextParams) (database.Subtask, error) {
	return db.subtask, nil
}

func (db *profileDB) CreateMsgChain(ctx context.Context, arg database.CreateMsgChainParams) (database.Msgchain, error) {
	db.chains = append(db.chains, arg)
	return database.Msgchain{ID: int64(len(db.chains))}, ctx.Err()
}

type profileMsgLog struct {
	tools.MsgLogProvider
	messages []string
}

func (l *profileMsgLog) PutMsg(
	ctx context.Context, _ database.MsglogType, _, _ *int64, _ int64, _, msg string,
) (int64, error) {
	l.messages = append(l.messages, msg)
	return 1, ctx.Err()
}

func mainframeProfile(role string) database.AgentProfile {
	return database.AgentProfile{
		Key: "mainframe", Title: "Mainframe tester", Description: "d", Role: role, Model: "pentester", Enabled: true,
		Tools: json.RawMessage(`["terminal"]`), Subagents: json.RawMessage(`[]`),
	}
}

func profileFlowProvider(db *profileDB, log *profileMsgLog) *flowProvider {
	fp := newFlowProvider()
	fp.db, fp.flowID, fp.userID, fp.msgLog = db, 1, 3, log
	fp.Provider = presetProvider{Provider: mock.NewProvider(provider.ProviderCustom, "custom", "m")}
	fp.prompter = templates.NewDefaultPrompter()
	return fp
}

func startChain(t *testing.T, fp *flowProvider, db *profileDB) (string, string) {
	t.Helper()
	_, err := fp.PrepareAgentChain(t.Context(), 7, db.subtask.ID)
	require.NoError(t, err)
	created := db.chains[len(db.chains)-1]
	var chain []llms.MessageContent
	require.NoError(t, json.Unmarshal(created.Chain, &chain))
	return created.Model, chain[0].Parts[0].(llms.TextContent).Text
}

func TestProfile_PrepareAgentChain_RunsTheSubtaskAsItsProfileAndKeepsThatContent(t *testing.T) {
	db := &profileDB{
		subtask: database.Subtask{ID: 11, TaskID: 7, Title: "s", Description: "d", Profile: "mainframe"},
		own:     []database.AgentProfile{mainframeProfile("Probe the mainframe first.")},
		stored:  map[int64]json.RawMessage{},
	}
	fp := profileFlowProvider(db, &profileMsgLog{})

	model, system := startChain(t, fp, db)

	assert.Equal(t, "model-of-pentester", model)
	assert.Contains(t, system, "act as the Mainframe tester")
	assert.Contains(t, system, "Probe the mainframe first.")

	db.own = []database.AgentProfile{mainframeProfile("An edited role.")}
	_, system = startChain(t, fp, db)

	assert.Contains(t, system, "Probe the mainframe first.", "a started subtask keeps the content it started with")
	assert.NotContains(t, system, "An edited role.")
	assert.Equal(t, pconfig.OptionsTypePentester, fp.presetOfSubtask(t.Context(), 11))
}

func TestProfile_PrepareAgentChain_LeavesTheUniversalAgentAsItWas(t *testing.T) {
	db := &profileDB{subtask: database.Subtask{ID: 11, TaskID: 7, Profile: "universal"}, stored: map[int64]json.RawMessage{}}

	model, system := startChain(t, profileFlowProvider(db, &profileMsgLog{}), db)

	assert.Equal(t, "model-of-primary_agent", model)
	assert.NotContains(t, system, "## YOUR ROLE")
	assert.Empty(t, db.stored)
}

func TestProfile_PrepareAgentChain_FallsBackAndSaysSoWhenTheProfileIsGone(t *testing.T) {
	db := &profileDB{subtask: database.Subtask{ID: 11, TaskID: 7, Profile: "deleted-one"}, stored: map[int64]json.RawMessage{}}
	log := &profileMsgLog{}

	model, system := startChain(t, profileFlowProvider(db, log), db)

	assert.Equal(t, "model-of-primary_agent", model)
	assert.NotContains(t, system, "## YOUR ROLE")
	assert.Equal(t, []database.UpdateSubtaskProfileParams{{Profile: "universal", ID: 11}}, db.resets)
	require.Len(t, log.messages, 1)
	assert.Contains(t, log.messages[0], "`deleted-one` is not available")
}

func TestProfile_PrepareAgentChain_FailsWhenTheStoredProfileCannotBeRead(t *testing.T) {
	lost := errors.New("connection lost")
	db := &profileDB{subtask: database.Subtask{ID: 11, TaskID: 7, Profile: "recon"}, storeErr: lost}

	_, err := profileFlowProvider(db, &profileMsgLog{}).PrepareAgentChain(t.Context(), 7, 11)

	assert.ErrorIs(t, err, lost)
	assert.Empty(t, db.resets, "an unreadable database must not turn the subtask into a universal one")
}

// ownPrompt is a user's primary agent prompt without the place for a role.
type ownPrompt struct {
	templates.Prompter
}

func (p ownPrompt) RenderTemplate(promptType templates.PromptType, params any) (string, error) {
	if promptType == templates.PromptTypePrimaryAgent {
		return "My own prompt.", nil
	}
	return p.Prompter.RenderTemplate(promptType, params)
}

func TestProfile_WithRole_AddsTheRoleACustomPromptHasNoPlaceFor(t *testing.T) {
	db := &profileDB{
		subtask: database.Subtask{ID: 11, TaskID: 7, Profile: "mainframe"},
		own:     []database.AgentProfile{mainframeProfile("Probe the mainframe first.")},
		stored:  map[int64]json.RawMessage{},
	}
	fp := profileFlowProvider(db, &profileMsgLog{})
	fp.prompter = ownPrompt{Prompter: fp.prompter}

	_, system := startChain(t, fp, db)

	assert.Equal(t, "My own prompt.\n\n## YOUR ROLE\n\n<role>\nProbe the mainframe first.\n</role>", system)
}

func TestProfile_ProfileCallLimit_OnlyLowersTheLimitOfTheInstallation(t *testing.T) {
	fp := &flowProvider{maxGACallsLimit: 40}

	assert.Equal(t, []int{40, 12, 40, 6}, []int{
		fp.profileCallLimit(0), fp.profileCallLimit(12), fp.profileCallLimit(400), fp.profileCallLimit(1),
	})
}

func TestProfile_PerformAgentChain_StopsTheSubtaskAgentAtTheLimitOfItsProfile(t *testing.T) {
	for name, tc := range map[string]struct {
		run     profileRun
		wantErr string
	}{
		"the chain of the subtask":          {run: profileRun{chainID: 1, maxCalls: 7}, wantErr: "maximum iterations (7)"},
		"a chain it delegates to keeps its": {run: profileRun{chainID: 2, maxCalls: 7}, wantErr: "maximum iterations (8)"},
	} {
		t.Run(name, func(t *testing.T) {
			fp := newFlowProvider()
			fp.db, fp.flowID, fp.maxGACallsLimit, fp.maxLACallsLimit = &performerScopeQuerier{}, 42, 10, 8
			fp.Provider = &toolLoopModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "openai", "gpt-5.6-sol")}
			fp.prompter = templates.NewDefaultPrompter()
			executor := &loopExecutor{}
			ctx := context.WithValue(t.Context(), profileRunKey{}, tc.run)

			err := fp.performAgentChain(ctx, pconfig.OptionsTypeSearcher, 1, nil, nil, nil, executor, nil)

			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// toolLoopModel calls a tool with new arguments on every turn.
type toolLoopModel struct {
	*mock.Provider
	turns int
}

func (m *toolLoopModel) CallWithTools(
	context.Context, pconfig.ProviderOptionsType, []llms.MessageContent, []llms.Tool, streaming.Callback,
) (*llms.ContentResponse, error) {
	m.turns++
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: []llms.ToolCall{{
		ID: fmt.Sprint("call_", m.turns), Type: "function", FunctionCall: &llms.FunctionCall{
			Name: tools.PatchFlowSubtasksToolName, Arguments: fmt.Sprintf(`{"task_id":%d}`, m.turns),
		},
	}}}}}, nil
}

type loopExecutor struct {
	tools.ContextToolsExecutor
}

func (loopExecutor) Tools() []llms.Tool {
	return []llms.Tool{{Type: "function", Function: &llms.FunctionDefinition{Name: tools.PatchFlowSubtasksToolName}}}
}

func (loopExecutor) IsBarrierFunction(string) bool         { return false }
func (loopExecutor) IsFunctionExists(string) bool          { return false }
func (loopExecutor) GetBarrierToolNames() []string         { return nil }
func (loopExecutor) GetBarrierTools() []tools.FunctionInfo { return nil }

func (loopExecutor) GetToolSchema(string) (*schema.Schema, error) {
	return nil, errPerformerNoSchema
}

func (loopExecutor) Execute(context.Context, int64, string, string, string, string, json.RawMessage) (string, error) {
	return "ok", nil
}
