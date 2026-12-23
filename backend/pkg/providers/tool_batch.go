package providers

import (
	"context"
	"encoding/json"
	"sync"

	"defendit/pkg/providers/pconfig"
	"defendit/pkg/tools"

	"github.com/vxcontrol/langchaingo/llms"
)

// maxParallelToolCalls bounds the calls of one answer that run at once.
const maxParallelToolCalls = 4

// batchSize returns how many calls from start run together: neighbours that only read. A call equal
// to the one before it runs alone, because the repetition guard answers it from that one's result.
func batchSize(
	calls []llms.ToolCall,
	start int,
	executor tools.ContextToolsExecutor,
	detector *repeatingDetector,
) int {
	parallel, ok := executor.(ParallelTools)
	if !ok {
		return 1
	}

	var previous llms.FunctionCall
	if n := len(detector.funcCalls); n > 0 {
		previous = detector.funcCalls[n-1]
	}

	size := 0
	for _, call := range calls[start:] {
		if call.FunctionCall == nil ||
			!parallel.ParallelSafe(call.FunctionCall.Name, json.RawMessage(call.FunctionCall.Arguments)) {
			break
		}
		cleared := detector.clearCallArguments(call.FunctionCall)
		if cleared.Name == previous.Name && cleared.Arguments == previous.Arguments {
			break
		}
		previous = cleared
		size++
	}

	return max(size, 1)
}

// startToolCalls runs a batch and returns one channel per call, in the order of the answer.
func (fp *flowProvider) startToolCalls(
	ctx context.Context,
	optAgentType pconfig.ProviderOptionsType,
	chainID int64,
	result *callResult,
	start, size int,
	executor tools.ContextToolsExecutor,
	taskID, subtaskID *int64,
	running *sync.WaitGroup,
) []<-chan toolOutcome {
	outcomes := make([]<-chan toolOutcome, size)
	slots := make(chan struct{}, maxParallelToolCalls)
	for i := range size {
		done := make(chan toolOutcome, 1)
		outcomes[i] = done
		slots <- struct{}{}
		running.Add(1)
		go func() {
			defer running.Done()
			defer func() { <-slots }()
			done <- fp.invokeToolCall(ctx, optAgentType, chainID, start+i, result, executor, taskID, subtaskID)
		}()
	}
	return outcomes
}
