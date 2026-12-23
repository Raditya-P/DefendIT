package tools

import "encoding/json"

// parallelSafeTools only read, so calls of them may run beside each other. A tool is unsafe unless
// it is listed here; an MCP function is safe when its approved definition says it only reads.
var parallelSafeTools = map[string]bool{
	WebSearchToolName:      true,
	BrowserToolName:        true,
	SearchInMemoryToolName: true,
	SearchGuideToolName:    true,
	SearchAnswerToolName:   true,
	SearchCodeToolName:     true,
	GraphitiSearchToolName: true,

	SearchToolCallsToolName:   true,
	ReadToolCallToolName:      true,
	SearchAttackChainToolName: true,
}

// ParallelSafe reports that this call only reads. The file tool is safe for reading alone, and a
// function the executor does not have is not safe.
func (ce *customExecutor) ParallelSafe(name string, args json.RawMessage) bool {
	if _, ok := ce.handlers[name]; !ok {
		return false
	}
	if _, barrier := ce.barriers[name]; barrier {
		return false
	}
	if name == FileToolName {
		var action FileAction
		return json.Unmarshal(args, &action) == nil && action.effective() == ReadFile
	}
	return parallelSafeTools[name] || ce.readOnly[name]
}
