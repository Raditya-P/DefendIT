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

func TestPlugins_ImportPlugin_ReplacesThePluginOfTheSameName(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	owner, stranger := seedUser(t, db), int64(1) // the administrator of a new installation
	params := database.ImportPluginParams{
		Name: "recon-kit", Title: "Recon Kit", Version: "1", Servers: json.RawMessage(`[]`), Warnings: json.RawMessage(`[]`), UserID: owner,
		SkillNames: []string{"scan", "report"}, SkillDescriptions: []string{"scans", "reports, \"quoted\""}, SkillInstructions: []string{"a", "b\n{c}"},
		SkillFileNames: []string{`["x.sh"]`, `[]`}, SkillFiles: [][]byte{{0, 1, 255}, nil},
		ProfileKeys: []string{"mainframe", "gone"}, ProfileContents: []string{`{"key":"mainframe","role":"a"}`, `{"key":"gone"}`},
	}
	first, err := q.ImportPlugin(t.Context(), params)
	require.NoError(t, err)
	assert.True(t, first.Enabled)

	skill := func(user int64, name string) (database.PluginSkill, error) {
		return q.GetUserEnabledSkill(t.Context(), database.GetUserEnabledSkillParams{UserID: user, PluginName: "recon-kit", SkillName: name})
	}
	scan, err := skill(owner, "scan")
	require.NoError(t, err)
	assert.Equal(t, []byte{0, 1, 255}, scan.Files)
	report, err := skill(owner, "report")
	require.NoError(t, err)
	assert.Nil(t, report.Files)
	assert.Equal(t, "b\n{c}", report.Instructions)
	assert.Equal(t, "reports, \"quoted\"", report.Description)
	_, err = skill(stranger, "scan")
	assert.ErrorIs(t, err, sql.ErrNoRows)

	_, err = q.SetPluginEnabled(t.Context(), database.SetPluginEnabledParams{Enabled: false, ID: first.ID, UserID: owner})
	require.NoError(t, err)
	_, err = skill(owner, "scan")
	assert.ErrorIs(t, err, sql.ErrNoRows, "a plugin that is off offers nothing")
	offered, err := q.GetUserEnabledSkills(t.Context(), owner)
	require.NoError(t, err)
	assert.Empty(t, offered)

	params.Version = "2"
	params.SkillNames, params.SkillDescriptions, params.SkillInstructions = []string{"scan", "exploit"}, []string{"scans more", "exploits"}, []string{"a2", "e"}
	params.SkillFileNames, params.SkillFiles = []string{`[]`, `[]`}, [][]byte{nil, nil}
	params.ProfileKeys, params.ProfileContents = []string{"mainframe"}, []string{`{"key":"mainframe","role":"b"}`}
	second, err := q.ImportPlugin(t.Context(), params)
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, "2", second.Version)
	assert.False(t, second.Enabled)

	stored, err := q.GetUserPluginSkills(t.Context(), owner)
	require.NoError(t, err)
	got := map[string]string{}
	for _, s := range stored {
		got[s.Name] = s.Description
	}
	assert.Equal(t, map[string]string{"scan": "scans more", "exploit": "exploits"}, got)
	fromPlugins, err := q.GetUserPluginProfiles(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, fromPlugins, 1, "a new version of a plugin replaces its agent profiles")
	assert.JSONEq(t, `{"key":"mainframe","role":"b"}`, string(fromPlugins[0].Content))
	assert.Equal(t, "recon-kit", fromPlugins[0].PluginName)
	assert.False(t, fromPlugins[0].PluginEnabled)

	params.UserID = stranger
	theirs, err := q.ImportPlugin(t.Context(), params)
	require.NoError(t, err)
	assert.NotEqual(t, first.ID, theirs.ID)
	_, err = q.DeletePlugin(t.Context(), database.DeletePluginParams{ID: theirs.ID, UserID: owner})
	assert.ErrorIs(t, err, sql.ErrNoRows)
	_, err = q.DeletePlugin(t.Context(), database.DeletePluginParams{ID: theirs.ID, UserID: stranger})
	assert.NoError(t, err)
}

func TestPlugins_ImportPlugin_TakesAPluginWithoutSkills(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	owner := seedUser(t, db)

	_, err := q.ImportPlugin(t.Context(), database.ImportPluginParams{
		Name: "servers-only", Title: "S", Servers: json.RawMessage(`[{"name":"a"}]`), Warnings: json.RawMessage(`[]`), UserID: owner,
		SkillNames: []string{}, SkillDescriptions: []string{}, SkillInstructions: []string{}, SkillFileNames: []string{}, SkillFiles: [][]byte{},
		ProfileKeys: []string{}, ProfileContents: []string{},
	})
	require.NoError(t, err)

	stored, err := q.GetUserPlugins(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	assert.JSONEq(t, `[{"name":"a"}]`, string(stored[0].Servers))
}
