//go:build postgres

package database_test

import (
	"database/sql"
	"encoding/json"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentProfiles_CreateAgentProfile_KeepsKeysApartPerUser(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	owner, stranger := seedUser(t, db), int64(1)
	params := database.CreateAgentProfileParams{
		Key: "mine", Title: "Mine", Description: "d", Role: "r", Model: "coder",
		Tools: json.RawMessage(`["file"]`), Subagents: json.RawMessage(`[]`), UserID: owner,
	}

	created, err := q.CreateAgentProfile(t.Context(), params)
	require.NoError(t, err)
	assert.True(t, created.Enabled)
	_, err = q.CreateAgentProfile(t.Context(), params)
	assert.ErrorContains(t, err, "agent_profiles_user_id_key_unique")
	params.UserID = stranger
	_, err = q.CreateAgentProfile(t.Context(), params)
	require.NoError(t, err)

	_, err = q.DeleteAgentProfile(t.Context(), database.DeleteAgentProfileParams{UserID: stranger, Key: "mine"})
	require.NoError(t, err)
	left, err := q.GetUserAgentProfiles(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, left, 1)

	for _, enabled := range []bool{false, true} {
		require.NoError(t, q.SetAgentProfileState(t.Context(), database.SetAgentProfileStateParams{
			UserID: owner, Key: "recon", Enabled: enabled,
		}))
	}
	states, err := q.GetUserAgentProfileStates(t.Context(), owner)
	require.NoError(t, err)
	assert.Equal(t, []database.AgentProfileState{{UserID: owner, Key: "recon", Enabled: true}}, states)
}

func TestAgentProfiles_CreateSubtaskProfile_KeepsTheFirstContentOfASubtask(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flow, err := q.CreateFlow(t.Context(), database.CreateFlowParams{
		Title: "t", Status: database.FlowStatusCreated, Model: "m", ModelProviderName: "openai",
		ModelProviderType: database.ProviderTypeOpenai, Language: "en", ToolCallIDTemplate: "x",
		Functions: []byte(`{}`), UserID: 1,
	})
	require.NoError(t, err)
	task, err := q.CreateTask(t.Context(), database.CreateTaskParams{
		Status: database.TaskStatusCreated, Title: "t", Input: "i", FlowID: flow.ID,
	})
	require.NoError(t, err)

	subtask, err := q.CreateSubtask(t.Context(), database.CreateSubtaskParams{
		Status: database.SubtaskStatusCreated, Title: "s", Description: "d", TaskID: task.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, "universal", subtask.Profile, "no profile means the universal one")

	_, err = q.GetSubtaskProfile(t.Context(), subtask.ID)
	assert.ErrorIs(t, err, sql.ErrNoRows)
	for _, content := range []string{`{"key":"first"}`, `{"key":"second"}`} {
		require.NoError(t, q.CreateSubtaskProfile(t.Context(), database.CreateSubtaskProfileParams{
			SubtaskID: subtask.ID, Content: json.RawMessage(content),
		}))
	}
	stored, err := q.GetSubtaskProfile(t.Context(), subtask.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"key":"first"}`, string(stored.Content))
}
