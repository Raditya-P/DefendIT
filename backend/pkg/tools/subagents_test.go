package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func subagentsOffer(t *testing.T, cfg *SubagentsConfig, names []string) (string, bool) {
	t.Helper()
	db := &ownProfilesDB{fakeContainerDB: fakeContainerDB{row: &database.Container{
		ID: 1, LocalID: sql.NullString{String: "primary", Valid: true},
	}}, own: []database.AgentProfile{{
		Key: "mine", Title: "Mine", Description: "Tests the mainframe.", Role: "r", Model: "coder", Enabled: true,
		Tools: json.RawMessage(`["file"]`), Subagents: json.RawMessage(`[]`),
	}}}
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }
	executor, err := profileExecutor(t, db).GetPrimaryExecutor(PrimaryExecutorConfig{
		TaskID: 1, SubtaskID: 2, Tools: names, Subagents: cfg,
		Adviser: handler, Barrier: handler, Coder: handler, Installer: handler,
		Memorist: handler, Pentester: handler, Searcher: handler,
	})
	require.NoError(t, err)
	for _, definition := range executor.Tools() {
		if definition.Function.Name == "run_subagents" {
			return definition.Function.Description, true
		}
	}
	return "", false
}

func TestSubagents_GetPrimaryExecutor_NamesTheProfilesTheCallerCanStart(t *testing.T) {
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }

	everyone, offered := subagentsOffer(t, &SubagentsConfig{Handler: handler, Parallel: 4}, []string{"run_subagents"})
	require.True(t, offered)
	assert.Contains(t, everyone, "At most 4 of them run at the same time")
	assert.Contains(t, everyone, "\n- mine (Mine): Tests the mainframe.")
	assert.Contains(t, everyone, "\n- recon (Reconnaissance specialist): ")

	limited, offered := subagentsOffer(t,
		&SubagentsConfig{Handler: handler, Parallel: 4, Allowed: []string{"mine"}}, []string{"run_subagents"})
	require.True(t, offered)
	assert.Contains(t, limited, "\n- mine (Mine): ")
	assert.NotContains(t, limited, "\n- recon ")
}

func TestSubagents_GetPrimaryExecutor_OffersNothingWithoutAHandlerOrTheTool(t *testing.T) {
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }

	_, offered := subagentsOffer(t, nil, []string{"run_subagents"})
	assert.False(t, offered, "the flow runs no sub-agents")

	_, offered = subagentsOffer(t, &SubagentsConfig{Handler: handler, Parallel: 4}, []string{"file"})
	assert.False(t, offered, "the profile does not list the tool")
}

func TestSubagents_ParseRunSubagents_RefusesNamesThatCannotBeFolders(t *testing.T) {
	for name, valid := range map[string]bool{
		"web-recon-2": true, "a": true, strings.Repeat("a", 32): true,
		"": false, "-a": false, "A": false, "a/b": false, "..": false, "a_b": false, strings.Repeat("a", 33): false,
	} {
		arguments, err := json.Marshal(map[string]any{
			"agents": []map[string]string{{"name": name, "profile": "p", "task": "t"}},
		})
		require.NoError(t, err)

		_, err = ParseRunSubagents(arguments)

		assert.Equal(t, valid, err == nil, "%q: %v", name, err)
	}
}

func TestSubagents_SubagentLabel_NamesOnlyTheWorkOfASubagent(t *testing.T) {
	assert.Equal(t, "ls", subagentLabel(context.Background(), "ls", " "))
	assert.Equal(t, "[recon] ls", subagentLabel(WithSubagent(context.Background(), "recon"), "ls", " "))
}
