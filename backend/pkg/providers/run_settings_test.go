package providers

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"unicode/utf8"

	"defendit/pkg/csum"
	"defendit/pkg/database"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"
	"defendit/pkg/providers/tester/mock"
	"defendit/pkg/templates"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
)

// budgetQuerier serves a flow whose owner gave each task 100 seconds, and a task that has used
// the given share of them.
type budgetQuerier struct {
	database.Querier

	used float64
}

func (q *budgetQuerier) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	return database.Flow{ID: id, TimeBudgetSeconds: sql.NullInt32{Int32: 100, Valid: true}}, ctx.Err()
}

func (q *budgetQuerier) GetTask(ctx context.Context, id int64) (database.Task, error) {
	return database.Task{ID: id, WorkSeconds: q.used}, ctx.Err()
}

func TestRunSettings_BudgetNotice_TellsEachShareOnce(t *testing.T) {
	db := &budgetQuerier{}
	fp := newFlowProvider()
	fp.db = db
	taskID := int64(1)
	say := func(chain int64, used float64) string {
		db.used = used
		return fp.budgetNotice(t.Context(), chain, &taskID, nil)
	}

	assert.Empty(t, say(1, 79))
	assert.Contains(t, say(1, 80), "[time budget of the task: 80% used]")
	assert.Empty(t, say(1, 90))
	assert.Contains(t, say(1, 100), "[time budget of the task: 100% used]")
	assert.Empty(t, say(1, 300))
	assert.Contains(t, say(2, 300), "100% used", "another agent of the task has not been told")
	assert.Empty(t, fp.budgetNotice(t.Context(), 3, nil, nil), "a call outside a task has no budget")
}

func TestRunSettings_BudgetNotice_IsNotRepeatedForAChainThatHoldsIt(t *testing.T) {
	fp := newFlowProvider()
	fp.db = &budgetQuerier{used: 85}
	taskID := int64(1)
	chain := []llms.MessageContent{{
		Role: llms.ChatMessageTypeTool,
		Parts: []llms.ContentPart{llms.ToolCallResponse{
			ToolCallID: "call_1", Name: "terminal", Content: "output\n\n[time budget of the task: 80% used] Most of ...",
		}},
	}}

	assert.Empty(t, fp.budgetNotice(t.Context(), 1, &taskID, chain))
}

func TestRunSettings_BoundPreviousTasks_CutsManyTasksToAPromptSizedWhole(t *testing.T) {
	tasks := make([]database.Task, 50)
	for i := range tasks {
		tasks[i] = database.Task{ID: int64(i), Input: strings.Repeat("ы", 2000), Result: strings.Repeat("r", 8000)}
	}

	bounded := boundPreviousTasks(tasks)

	require.Len(t, bounded, 50)
	total := 0
	for i, task := range bounded {
		assert.Equal(t, int64(i), task.ID)
		assert.True(t, strings.HasSuffix(task.Result, "[...truncated]"), "task %d: %q", i, task.Result[len(task.Result)-20:])
		assert.True(t, utf8.ValidString(task.Input), "task %d was cut inside a character", i)
		total += len(task.Input) + len(task.Result)
	}
	assert.Less(t, total, 80*1024)
	assert.Equal(t, 8000, len(tasks[0].Result), "the tasks handed in are left as they were")

	few := tasks[:3]
	assert.Equal(t, few, boundPreviousTasks(few))
}

type budgetChainQuerier struct {
	budgetQuerier
}

func (q *budgetChainQuerier) UpdateMsgChain(
	ctx context.Context, _ database.UpdateMsgChainParams,
) (database.Msgchain, error) {
	return database.Msgchain{}, ctx.Err()
}

func (q *budgetChainQuerier) CreateMsgChain(context.Context, database.CreateMsgChainParams) (database.Msgchain, error) {
	return database.Msgchain{}, nil
}

func (q *budgetChainQuerier) UpdateMsgChainUsage(
	ctx context.Context, _ database.UpdateMsgChainUsageParams,
) (database.Msgchain, error) {
	return database.Msgchain{}, ctx.Err()
}

func (q *budgetChainQuerier) GetFlowTasks(ctx context.Context, _ int64) ([]database.Task, error) {
	return []database.Task{{ID: 1, Input: "scan"}}, ctx.Err()
}

func (q *budgetChainQuerier) GetFlowSubtasks(ctx context.Context, _ int64) ([]database.Subtask, error) {
	return nil, ctx.Err()
}

func (q *budgetChainQuerier) GetSubtask(ctx context.Context, _ int64) (database.Subtask, error) {
	return database.Subtask{}, ctx.Err()
}

func TestRunSettings_PerformAgentChain_PutsTheNoticeUnderTheAnswerOfTheNextCall(t *testing.T) {
	model := &batchModel{
		Provider: mock.NewProvider(provider.ProviderOpenAI, "openai", "gpt-5.6-sol"),
		calls:    batchCalls([2]string{"read", `{"id":"1"}`}, [2]string{"write", `{"id":"2"}`}),
	}
	fp := newFlowProvider()
	fp.flowID = 42
	fp.db = &budgetChainQuerier{budgetQuerier: budgetQuerier{used: 120}}
	fp.Provider = model
	fp.prompter = templates.NewDefaultPrompter()
	taskID := int64(1)

	err := fp.performAgentChain(context.Background(), pconfig.OptionsTypeAssistant, 1, &taskID, nil, nil,
		&batchExecutor{during: map[string]int{}}, nil)

	require.NoError(t, err)
	require.Len(t, model.chains, 2)
	answers := batchAnswers(model.chains[1])
	require.Len(t, answers, 2)
	assert.True(t, strings.HasPrefix(answers[0], "result of 1\n\n[time budget of the task: 100% used]"), answers[0])
	assert.Equal(t, "result of 2", answers[1], "the agent is told once")
}

type presetSummarizer struct{ csum.Summarizer }

type presetQuerier struct {
	database.Querier

	preset string
}

func (q *presetQuerier) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	flow := database.Flow{ID: id}
	if q.preset != "" {
		flow.ContextPreset = database.NullContextPreset{
			ContextPreset: database.ContextPreset(q.preset), Valid: true,
		}
	}
	return flow, ctx.Err()
}

func TestRunSettings_ChainSummarizer_FollowsThePresetOfTheFlow(t *testing.T) {
	compact, balanced, fallback := &presetSummarizer{}, &presetSummarizer{}, &presetSummarizer{}
	db := &presetQuerier{}
	fp := newFlowProvider()
	fp.db = db
	fp.summarizer = fallback

	assert.Same(t, fallback, fp.chainSummarizer(t.Context()), "without presets")

	fp.summarizerPresets = map[database.ContextPreset]csum.Summarizer{"compact": compact, "balanced": balanced}
	assert.Same(t, balanced, fp.chainSummarizer(t.Context()))
	db.preset = "compact"
	assert.Same(t, compact, fp.chainSummarizer(t.Context()), "a change counts from the next step")
}
