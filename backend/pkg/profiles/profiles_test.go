package profiles

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const webFile = `---
key: web
title: "  Web   tester "
description: "Tests web applications: access control."
model: pentester
tools: [terminal, record_finding]
max-tool-calls: 20
subagents: [recon]
---

Stay in scope.
`

func TestProfiles_ParseFile_ReadsHeaderAndRole(t *testing.T) {
	p, err := ParseFile([]byte("\ufeff" + strings.ReplaceAll(webFile, "\n", "\r\n")))

	require.NoError(t, err)
	assert.Equal(t, Profile{
		Key: "web", Title: "Web tester", Description: "Tests web applications: access control.",
		Role: "Stay in scope.", Model: "pentester", Tools: []string{"terminal", "record_finding"},
		MaxToolCalls: 20, Subagents: []string{"recon"},
	}, p)
}

func TestProfiles_ParseFile_SaysWhatIsWrong(t *testing.T) {
	change := func(from, to string) string { return strings.Replace(webFile, from, to, 1) }
	tests := []struct {
		name, file, wantErr string
	}{
		{"no header", "Just text", "does not start with a header"},
		{"a header without end", "---\nkey: web\n", "has no end"},
		{"an unknown field", change("model:", "modle:"), "cannot be read"},
		{"a key with a capital", change("key: web", "key: Web"), "the key must have"},
		{"a key ending in a hyphen", change("key: web", "key: web-"), "the key must have"},
		{"a key of 61 characters", change("key: web", "key: "+strings.Repeat("a", 61)), "the key must have"},
		{"no title", change(`title: "  Web   tester "`, `title: " "`), "the title must have"},
		{"a long description", change("access control", strings.Repeat("a", 500)), "the description must have"},
		{"no role", change("Stay in scope.", ""), "the role is empty"},
		{"a role of 20001 characters", change("Stay in scope.", strings.Repeat("a", 20_001)), "the role is longer"},
		{"an unknown model", change("model: pentester", "model: assistant"), "the model preset must be"},
		{"no tools", change("tools: [terminal, record_finding]", "tools: []"), "at least one tool"},
		{"an unknown tool", change("record_finding]", "shell]"), `there is no tool "shell"`},
		{"a tool twice", change("record_finding]", "terminal]"), "listed twice"},
		{"five tool calls", change("max-tool-calls: 20", "max-tool-calls: 5"), "the maximum of tool calls"},
		{"itself as sub-agent", change("[recon]", "[web]"), "is not the key of another profile"},
		{"a sub-agent twice", change("[recon]", "[recon, recon]"), "is not the key of another profile"},
		{"a file of 100001 bytes", strings.Repeat("a", 100_001), "larger than"},
		{"bytes that are no text", "---\n\xff\n---\n", "not a text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseFile([]byte(tt.file))

			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestProfiles_File_IsReadBackUnchanged(t *testing.T) {
	want := Profile{
		Key: "x1", Title: "A: B", Description: "- not a list", Role: "# Heading\n\n---\n\nmore",
		Model: "coder", Tools: []string{"mcp", "file"}, MaxToolCalls: 6,
	}

	file, err := want.File()
	require.NoError(t, err)
	got, err := ParseFile(file)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}
