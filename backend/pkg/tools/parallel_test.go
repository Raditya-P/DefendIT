package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParallel_ParallelSafe_AllowsOnlyCallsThatRead(t *testing.T) {
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }
	ce := &customExecutor{
		handlers: map[string]ExecutorHandler{},
		barriers: map[string]struct{}{},
		readOnly: map[string]bool{"mcp__tracker__get": true},
	}
	for _, name := range []string{
		"web_search", "browser", "search_in_memory", "search_guide", "search_answer", "search_code",
		"graphiti_search", "file", "terminal", "store_guide", "mcp__tracker__get", "mcp__tracker__create",
		"search_tool_calls", "read_tool_call", "search_attack_chain", "record_attack_facts", "browser_read",
	} {
		ce.handlers[name] = handler
	}

	tests := []struct {
		name string
		tool string
		args string
		want bool
	}{
		{name: "web search", tool: "web_search", want: true},
		{name: "browser", tool: "browser", want: true},
		{name: "memory", tool: "search_in_memory", want: true},
		{name: "guides", tool: "search_guide", want: true},
		{name: "answers", tool: "search_answer", want: true},
		{name: "code", tool: "search_code", want: true},
		{name: "graphiti", tool: "graphiti_search", want: true},
		{name: "reading a file", tool: "file", args: `{"action":"read_file","path":"/a"}`, want: true},
		{name: "a file call with only a path reads", tool: "file", args: `{"path":"/a"}`, want: true},
		{name: "writing a file", tool: "file", args: `{"action":"write_file","path":"/a","content":"x"}`},
		{name: "content without an action writes", tool: "file", args: `{"path":"/a","content":"x"}`},
		{name: "a diff without an action edits", tool: "file", args: `{"path":"/a","diff":"@@"}`},
		{name: "arguments that do not parse", tool: "file", args: `{`},
		{name: "terminal", tool: "terminal"},
		{name: "storing a guide", tool: "store_guide"},
		{name: "recorded calls", tool: "search_tool_calls", want: true},
		{name: "one recorded call", tool: "read_tool_call", want: true},
		{name: "the attack chain", tool: "search_attack_chain", want: true},
		{name: "writing the attack chain", tool: "record_attack_facts"},
		{name: "the live browser, whose tab a read may move", tool: "browser_read"},
		{name: "a read-only MCP function", tool: "mcp__tracker__get", want: true},
		{name: "another MCP function", tool: "mcp__tracker__create"},
		{name: "a tool the agent does not have", tool: "sploitus"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := tt.args
			if args == "" {
				args = `{}`
			}
			assert.Equal(t, tt.want, ce.ParallelSafe(tt.tool, json.RawMessage(args)))
		})
	}
}
