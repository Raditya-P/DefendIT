package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/profiles"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func profileExecutor(t *testing.T, db database.Querier) *flowToolsExecutor {
	t.Helper()
	return &flowToolsExecutor{
		flowID: 1, userID: 3, cfg: &config.Config{AskUser: true}, db: db,
		docker: &fakeDockerClient{isRunning: true}, tlp: &recordingTermLog{},
	}
}

func primaryTools(t *testing.T, fte *flowToolsExecutor, names []string) []string {
	t.Helper()
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }
	executor, err := fte.GetPrimaryExecutor(PrimaryExecutorConfig{
		TaskID: 1, SubtaskID: 2, Tools: names,
		Adviser: handler, Barrier: handler, Coder: handler, Installer: handler,
		Memorist: handler, Pentester: handler, Searcher: handler,
	})
	require.NoError(t, err)
	var offered []string
	for _, definition := range executor.Tools() {
		offered = append(offered, definition.Function.Name)
	}
	return offered
}

func TestProfile_GetPrimaryExecutor_OffersTheToolsOfTheProfileInTheirOrder(t *testing.T) {
	db := &fakeContainerDB{row: &database.Container{ID: 1, LocalID: sql.NullString{String: "primary", Valid: true}}}

	fte := profileExecutor(t, db)
	fte.ap = &fakeAttackProvider{}

	offered := primaryTools(t, fte, []string{"file", "advice", "terminal", "read_tool_call", "search_guide", "mcp", "skills"})

	assert.Equal(t, []string{"done", "file", "advice", "terminal", "read_tool_call", "ask"}, offered,
		"the finish tool is always there; what the installation cannot provide or the profile does not list is left out")
}

func TestProfile_GetPrimaryExecutor_KeepsTheToolsOfTheUniversalProfileWithoutOne(t *testing.T) {
	offered := primaryTools(t, profileExecutor(t, &fakeContainerDB{}), nil)

	assert.Equal(t, []string{"done", "advice", "coder", "maintenance", "memorist", "pentester", "search", "ask"}, offered)
}

func TestProfile_GetPrimaryExecutor_KnowsEveryToolOfTheCatalogue(t *testing.T) {
	db := &fakeContainerDB{row: &database.Container{ID: 1, LocalID: sql.NullString{String: "primary", Valid: true}}}
	for _, tool := range profiles.Catalogue() {
		t.Run(tool.Name, func(t *testing.T) {
			primaryTools(t, profileExecutor(t, db), []string{tool.Name})
			if !slices.Contains([]string{"mcp", "skills", "live_browser"}, tool.Name) {
				assert.Contains(t, registryDefinitions, tool.Name)
			}
		})
	}
}

type ownProfilesDB struct {
	fakeContainerDB
	own []database.AgentProfile
}

func (db *ownProfilesDB) GetUserAgentProfiles(context.Context, int64) ([]database.AgentProfile, error) {
	return db.own, nil
}

func TestProfile_GetGeneratorExecutor_NamesTheProfilesToChooseFrom(t *testing.T) {
	handler := func(context.Context, string, json.RawMessage) (string, error) { return "", nil }
	db := &ownProfilesDB{fakeContainerDB: fakeContainerDB{row: &database.Container{ID: 1}}, own: []database.AgentProfile{{
		Key: "mine", Title: "Mine", Description: "Tests the mainframe.", Role: "r", Model: "coder", Enabled: true,
		Tools: json.RawMessage(`["file"]`), Subagents: json.RawMessage(`[]`),
	}}}
	fte := profileExecutor(t, db)

	generator, err := fte.GetGeneratorExecutor(GeneratorExecutorConfig{
		TaskID: 1, Memorist: handler, Searcher: handler, SubtaskList: handler,
	})
	require.NoError(t, err)
	refiner, err := fte.GetRefinerExecutor(RefinerExecutorConfig{
		TaskID: 1, Memorist: handler, Searcher: handler, SubtaskPatch: handler,
	})
	require.NoError(t, err)

	for function, executor := range map[string]ContextToolsExecutor{"subtask_list": generator, "subtask_patch": refiner} {
		var description string
		for _, definition := range executor.Tools() {
			if definition.Function.Name == function {
				description = definition.Function.Description
			}
		}
		assert.Contains(t, description, "\n- universal (Universal agent): ", function)
		assert.Contains(t, description, "\n- mine (Mine): Tests the mainframe.", function)
		assert.Contains(t, description, "\n- recon (Reconnaissance specialist): ", function)
	}
}

func TestProfile_DescribeProfiles_BoundsALongList(t *testing.T) {
	entry := profiles.Entry{Profile: profiles.Profile{Key: "k", Title: "T", Description: strings.Repeat("é", 300)}}
	many := make([]profiles.Entry, 151)
	for i := range many {
		many[i] = entry
	}

	short := describeProfiles(many[:1])
	long := describeProfiles(many)

	assert.Contains(t, short, strings.Repeat("é", 300))
	assert.Equal(t, 150, strings.Count(long, "\n- k (T): "))
	assert.Contains(t, long, "(T): "+strings.Repeat("é", 200)+"…\n")
}
