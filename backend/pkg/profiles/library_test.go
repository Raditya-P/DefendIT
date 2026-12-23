package profiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type store struct {
	own     []database.AgentProfile
	states  []database.AgentProfileState
	plugins []database.GetUserPluginProfilesRow
	err     error
	users   []int64
}

func (s *store) GetUserAgentProfiles(_ context.Context, userID int64) ([]database.AgentProfile, error) {
	s.users = append(s.users, userID)
	return s.own, s.err
}

func (s *store) GetUserAgentProfileStates(_ context.Context, userID int64) ([]database.AgentProfileState, error) {
	s.users = append(s.users, userID)
	return s.states, nil
}

func (s *store) GetUserPluginProfiles(_ context.Context, userID int64) ([]database.GetUserPluginProfilesRow, error) {
	s.users = append(s.users, userID)
	return s.plugins, nil
}

func ownRow(key string, enabled bool) database.AgentProfile {
	return database.AgentProfile{
		Key: key, Title: "Own " + key, Description: "d", Role: "r", Model: "coder", Enabled: enabled,
		Tools: json.RawMessage(`["file"]`), Subagents: json.RawMessage(`[]`),
		MaxToolCalls: sql.NullInt32{Int32: 9, Valid: true},
	}
}

func pluginRow(key, plugin string, enabled bool) database.GetUserPluginProfilesRow {
	content, _ := json.Marshal(Profile{Key: key, Title: plugin + " " + key, Description: "d", Role: "r", Model: "coder", Tools: []string{"file"}})
	return database.GetUserPluginProfilesRow{Key: key, Content: content, PluginName: plugin, PluginEnabled: enabled}
}

func TestLibrary_Load_DecidesWhichProfileAKeyStandsFor(t *testing.T) {
	broken := ownRow("broken", true)
	broken.Tools = json.RawMessage(`["gone"]`)
	db := &store{
		own: []database.AgentProfile{ownRow("mine", true), ownRow("off", false), ownRow("shared", true), ownRow("recon", true), broken},
		states: []database.AgentProfileState{
			{Key: "coder", Enabled: false}, {Key: "universal", Enabled: false}, {Key: "quiet", Enabled: false},
		},
		plugins: []database.GetUserPluginProfilesRow{
			pluginRow("shared", "kit", true), pluginRow("extra", "kit", true), pluginRow("quiet", "kit", true),
			pluginRow("asleep", "sleeper", false),
		},
	}

	library, err := Load(t.Context(), db, 7)

	require.NoError(t, err)
	assert.Equal(t, []int64{7, 7, 7}, db.users)
	for key, want := range map[string]string{
		"mine": "mine", " MINE ": "mine", "extra": "extra", "off": "universal", "coder": "universal",
		"universal": "universal", "quiet": "universal", "asleep": "universal", "broken": "universal",
		"nothing": "universal", "": "universal",
	} {
		assert.Equal(t, want, library.Resolve(key), "key %q", key)
	}

	shared, ok := library.Get("shared")
	require.True(t, ok)
	assert.Equal(t, "Own shared", shared.Title, "an own profile takes precedence over one of a plugin")
	assert.Equal(t, 9, shared.MaxToolCalls)
	recon, ok := library.Get("recon")
	require.True(t, ok)
	assert.Equal(t, SourceBuiltin, recon.Source, "a built-in key is reserved")

	offered := library.Offered()
	var first []string
	for _, e := range offered[:5] {
		first = append(first, e.Title)
	}
	assert.Equal(t, []string{"Universal agent", "Own mine", "Own shared", "kit extra", "Penetration tester"}, first)
	for _, e := range offered {
		assert.True(t, e.Enabled, e.Key)
		assert.NotEqual(t, "coder", e.Key)
	}
}

func TestLibrary_Load_PassesOnAStoreError(t *testing.T) {
	lost := errors.New("connection lost")

	_, err := Load(t.Context(), &store{err: lost}, 1)

	assert.ErrorIs(t, err, lost)
}
