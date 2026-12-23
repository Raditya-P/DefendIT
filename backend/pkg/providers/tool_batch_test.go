package providers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"
	"defendit/pkg/providers/tester/mock"
	"defendit/pkg/templates"
	"defendit/pkg/tools"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

// batchExecutor runs "read" calls side by side and "write" calls alone. A call waits until as many
// calls as its "with" argument names have started, which fails for calls that run in turn.
type batchExecutor struct {
	tools.ContextToolsExecutor

	mx      sync.Mutex
	running int
	started int
	peak    int
	// during holds, per call, how many calls were running when it started to do its work.
	during map[string]int
	order  []string
}

type batchArgs struct {
	ID   string `json:"id"`
	With int    `json:"with,omitempty"`
	Fail bool   `json:"fail,omitempty"`
	Wait int    `json:"wait,omitempty"`
}

func (e *batchExecutor) ParallelSafe(name string, _ json.RawMessage) bool { return name == "read" }

func (e *batchExecutor) Tools() []llms.Tool {
	return []llms.Tool{{Type: "function", Function: &llms.FunctionDefinition{Name: "read"}}}
}

func (e *batchExecutor) IsBarrierFunction(string) bool { return false }

func (e *batchExecutor) IsFunctionExists(string) bool { return true }

func (e *batchExecutor) Execute(
	ctx context.Context, _ int64, _, name, _, _ string, raw json.RawMessage,
) (string, error) {
	var args batchArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "", err
	}

	e.mx.Lock()
	e.running++
	e.started++
	e.peak = max(e.peak, e.running)
	e.mx.Unlock()
	defer func() {
		e.mx.Lock()
		e.running--
		e.order = append(e.order, args.ID)
		e.mx.Unlock()
	}()

	deadline := time.After(5 * time.Second)
	for {
		e.mx.Lock()
		started := e.started
		e.mx.Unlock()
		if started >= args.With {
			break
		}
		select {
		case <-time.After(time.Millisecond):
		case <-deadline:
			return "", errors.New("the other calls of the batch never started")
		}
	}
	// Long enough for a call that should not be running yet to show up.
	time.Sleep(time.Duration(args.Wait) * time.Millisecond)
	e.mx.Lock()
	e.during[args.ID] = e.running
	e.mx.Unlock()

	if args.Fail {
		return "", context.Canceled
	}
	return "result of " + args.ID, ctx.Err()
}

type batchModel struct {
	*mock.Provider

	calls  []llms.ToolCall
	chains [][]llms.MessageContent
}

func (m *batchModel) CallWithTools(
	_ context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, _ []llms.Tool, _ streaming.Callback,
) (*llms.ContentResponse, error) {
	m.chains = append(m.chains, slices.Clone(chain))
	if len(m.chains) == 1 {
		return &llms.ContentResponse{Choices: []*llms.ContentChoice{{ToolCalls: m.calls}}}, nil
	}
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "done"}}}, nil
}

type batchQuerier struct {
	performerScopeQuerier

	stored []string
}

func (q *batchQuerier) UpdateMsgChain(
	ctx context.Context, arg database.UpdateMsgChainParams,
) (database.Msgchain, error) {
	q.stored = append(q.stored, string(arg.Chain))
	return database.Msgchain{}, ctx.Err()
}

func batchCalls(calls ...[2]string) []llms.ToolCall {
	result := make([]llms.ToolCall, 0, len(calls))
	for i, call := range calls {
		result = append(result, llms.ToolCall{
			ID: "call_" + string(rune('a'+i)), Type: "function",
			FunctionCall: &llms.FunctionCall{Name: call[0], Arguments: call[1]},
		})
	}
	return result
}

func runBatch(t *testing.T, calls []llms.ToolCall) (*batchExecutor, *batchModel, *batchQuerier, error) {
	t.Helper()

	executor := &batchExecutor{during: map[string]int{}}
	model := &batchModel{Provider: mock.NewProvider(provider.ProviderOpenAI, "openai", "gpt-5.6-sol"), calls: calls}
	db := &batchQuerier{}
	fp := newFlowProvider()
	fp.flowID = 42
	fp.db = db
	fp.Provider = model
	fp.prompter = templates.NewDefaultPrompter()

	err := fp.performAgentChain(context.Background(), pconfig.OptionsTypeAssistant, 1, nil, nil, nil, executor, nil)

	return executor, model, db, err
}

// answers are the results of the calls in the order the agent reads them.
func batchAnswers(chain []llms.MessageContent) []string {
	var answers []string
	for _, message := range chain {
		for _, part := range message.Parts {
			if response, ok := part.(llms.ToolCallResponse); ok {
				answers = append(answers, response.Content)
			}
		}
	}
	return answers
}

func TestToolBatch_PerformAgentChain_RunsReadsTogetherAndKeepsTheOrderAsked(t *testing.T) {
	executor, model, _, err := runBatch(t, batchCalls(
		[2]string{"read", `{"id":"1","with":3,"wait":60}`},
		[2]string{"read", `{"id":"2","with":3,"wait":30}`},
		[2]string{"read", `{"id":"3","with":3}`},
		[2]string{"write", `{"id":"4","wait":20}`},
		[2]string{"read", `{"id":"5"}`},
	))

	require.NoError(t, err)
	require.Len(t, model.chains, 2)
	assert.Equal(t, []string{
		"result of 1", "result of 2", "result of 3", "result of 4", "result of 5",
	}, batchAnswers(model.chains[1]))
	assert.Equal(t, []string{"3", "2", "1", "4", "5"}, executor.order, "the reads did not finish in their own time")
	assert.Equal(t, 1, executor.during["4"], "a write ran beside another call")
}

func TestToolBatch_PerformAgentChain_RunsAtMostFourCallsAtOnce(t *testing.T) {
	calls := make([][2]string, 9)
	for i := range calls {
		calls[i] = [2]string{"read", `{"id":"` + string(rune('0'+i)) + `","wait":30}`}
	}

	executor, _, _, err := runBatch(t, batchCalls(calls...))

	require.NoError(t, err)
	assert.Equal(t, 4, executor.peak)
}

func TestToolBatch_PerformAgentChain_KeepsWhatFinishedBeforeAStop(t *testing.T) {
	_, _, db, err := runBatch(t, batchCalls(
		[2]string{"read", `{"id":"1","with":3}`},
		[2]string{"read", `{"id":"2","with":3,"fail":true}`},
		[2]string{"read", `{"id":"3","with":3,"wait":20}`},
		[2]string{"write", `{"id":"4"}`},
	))

	require.ErrorIs(t, err, context.Canceled)
	require.NotEmpty(t, db.stored)
	last := db.stored[len(db.stored)-1]
	assert.Contains(t, last, "result of 1")
	assert.Contains(t, last, "result of 3")
	assert.NotContains(t, last, "result of 4", "a call after the stop was run")
	assert.Less(t, strings.Index(last, "result of 1"), strings.Index(last, "result of 3"))
}

func TestToolBatch_BatchSize_GroupsNeighboursThatOnlyReadAndDifferFromTheOneBefore(t *testing.T) {
	read := func(id string) [2]string { return [2]string{"read", `{"id":"` + id + `"}`} }
	write := [2]string{"write", `{"id":"w"}`}

	tests := []struct {
		name     string
		calls    []llms.ToolCall
		previous string
		want     int
	}{
		{name: "reads up to a write", calls: batchCalls(read("1"), read("2"), write, read("3")), want: 2},
		{name: "a write alone", calls: batchCalls(write, read("1")), want: 1},
		{name: "a repeat ends the group", calls: batchCalls(read("1"), read("2"), read("2"), read("3")), want: 2},
		{name: "a repeat of the last answer runs alone", calls: batchCalls(read("1"), read("2")), previous: "1", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			detector := &repeatingDetector{}
			if tt.previous != "" {
				detector.detect(batchCalls(read(tt.previous))[0])
			}
			assert.Equal(t, tt.want, batchSize(tt.calls, 0, &batchExecutor{}, detector))
		})
	}
}
