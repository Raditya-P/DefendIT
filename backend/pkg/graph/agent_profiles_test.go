package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/graph/model"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type agentProfilesDB struct {
	database.Querier
	rows   []database.AgentProfile
	states []database.AgentProfileState
	extra  int64
}

func (db *agentProfilesDB) GetUserAgentProfiles(_ context.Context, userID int64) ([]database.AgentProfile, error) {
	var own []database.AgentProfile
	for _, row := range db.rows {
		if row.UserID == userID {
			own = append(own, row)
		}
	}
	return own, nil
}

func (db *agentProfilesDB) GetUserAgentProfileStates(context.Context, int64) ([]database.AgentProfileState, error) {
	return db.states, nil
}

func (db *agentProfilesDB) GetUserPluginProfiles(context.Context, int64) ([]database.GetUserPluginProfilesRow, error) {
	return nil, nil
}

func (db *agentProfilesDB) CountUserAgentProfiles(context.Context, int64) (int64, error) {
	return int64(len(db.rows)) + db.extra, nil
}

func (db *agentProfilesDB) index(userID int64, key string) int {
	return slices.IndexFunc(db.rows, func(r database.AgentProfile) bool { return r.UserID == userID && r.Key == key })
}

func (db *agentProfilesDB) CreateAgentProfile(ctx context.Context, arg database.CreateAgentProfileParams) (database.AgentProfile, error) {
	if db.index(arg.UserID, arg.Key) >= 0 {
		return database.AgentProfile{}, &pq.Error{Code: "23505"}
	}
	row := database.AgentProfile{
		Key: arg.Key, Title: arg.Title, Description: arg.Description, Role: arg.Role, Model: arg.Model,
		Tools: arg.Tools, MaxToolCalls: arg.MaxToolCalls, Subagents: arg.Subagents, UserID: arg.UserID, Enabled: true,
	}
	db.rows = append(db.rows, row)
	return row, ctx.Err()
}

func (db *agentProfilesDB) UpdateAgentProfile(ctx context.Context, arg database.UpdateAgentProfileParams) (database.AgentProfile, error) {
	i := db.index(arg.UserID, arg.Key)
	if i < 0 {
		return database.AgentProfile{}, sql.ErrNoRows
	}
	db.rows[i].Title, db.rows[i].MaxToolCalls = arg.Title, arg.MaxToolCalls
	return db.rows[i], ctx.Err()
}

func (db *agentProfilesDB) SetAgentProfileEnabled(ctx context.Context, arg database.SetAgentProfileEnabledParams) (database.AgentProfile, error) {
	i := db.index(arg.UserID, arg.Key)
	db.rows[i].Enabled = arg.Enabled
	return db.rows[i], ctx.Err()
}

func (db *agentProfilesDB) SetAgentProfileState(ctx context.Context, arg database.SetAgentProfileStateParams) error {
	db.states = append(db.states, database.AgentProfileState(arg))
	return ctx.Err()
}

func (db *agentProfilesDB) DeleteAgentProfile(ctx context.Context, arg database.DeleteAgentProfileParams) (database.AgentProfile, error) {
	i := db.index(arg.UserID, arg.Key)
	if i < 0 {
		return database.AgentProfile{}, sql.ErrNoRows
	}
	db.rows = slices.Delete(db.rows, i, i+1)
	return database.AgentProfile{}, ctx.Err()
}

func agentProfileResolver(db *agentProfilesDB) *Resolver {
	r := graphResolver(&graphDB{})
	r.DB = db
	return r
}

func agentProfileInput(key string) model.AgentProfileInput {
	return model.AgentProfileInput{
		Key: key, Title: "Mine", Description: "d", Role: "r", Model: model.AgentProfileModelCoder, Tools: []string{"file"},
		Subagents: []string{},
	}
}

func TestAgentProfiles_CreateAgentProfile_RefusesWhatCannotBeKept(t *testing.T) {
	ctx := graphSessionContext("settings.profiles.edit")
	db := &agentProfilesDB{}
	mutation := agentProfileResolver(db).Mutation()

	created, err := mutation.CreateAgentProfile(ctx, agentProfileInput("mine"))
	require.NoError(t, err)
	assert.Equal(t, "user", string(created.Source))
	assert.Equal(t, int64(1), db.rows[0].UserID)

	zero := 0
	withZero := agentProfileInput("zero")
	withZero.MaxToolCalls = &zero
	for name, tc := range map[string]struct {
		input   model.AgentProfileInput
		wantErr string
	}{
		"the key of a built-in profile": {agentProfileInput("recon"), "DefendIT ships a profile"},
		"a key used already":            {agentProfileInput("mine"), "you already have"},
		"a maximum of zero":             {withZero, "the maximum of tool calls"},
		"an invalid key":                {agentProfileInput("No"), "the key must have"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mutation.CreateAgentProfile(ctx, tc.input)

			assert.ErrorContains(t, err, tc.wantErr)
			assert.Len(t, db.rows, 1)
		})
	}

	db.extra = 199
	_, err = mutation.CreateAgentProfile(ctx, agentProfileInput("one-too-many"))
	assert.ErrorContains(t, err, "at most 200")
}

func TestAgentProfiles_ImportAgentProfile_AddsTheFileAsAnOwnProfile(t *testing.T) {
	db := &agentProfilesDB{}
	mutation := agentProfileResolver(db).Mutation()

	imported, err := mutation.ImportAgentProfile(graphSessionContext("settings.profiles.edit"),
		"---\nkey: shared\ntitle: Shared\ndescription: d\nmodel: coder\ntools: [file]\nmax-tool-calls: 8\n---\n\nr\n")

	require.NoError(t, err)
	require.NotNil(t, imported.MaxToolCalls)
	assert.Equal(t, 8, *imported.MaxToolCalls)

	file, err := agentProfileResolver(db).Query().AgentProfileFile(graphSessionContext("settings.profiles.view"), "shared", nil)
	require.NoError(t, err)
	assert.Contains(t, file, "key: shared\n")
	assert.Contains(t, file, "max-tool-calls: 8\n")
}

func TestAgentProfiles_UpdateAgentProfile_KeepsTheKey(t *testing.T) {
	ctx := graphSessionContext("settings.profiles.edit")
	db := &agentProfilesDB{rows: []database.AgentProfile{
		{Key: "theirs", UserID: 2, Tools: json.RawMessage(`["file"]`), Subagents: json.RawMessage(`[]`)},
	}}
	mutation := agentProfileResolver(db).Mutation()

	_, err := mutation.UpdateAgentProfile(ctx, "mine", agentProfileInput("other"))
	assert.ErrorContains(t, err, "cannot be changed")
	_, err = mutation.UpdateAgentProfile(ctx, "theirs", agentProfileInput("theirs"))
	assert.ErrorIs(t, err, errNoAgentProfile, "another user's profile")
	_, err = mutation.DeleteAgentProfile(ctx, "theirs")
	assert.ErrorIs(t, err, errNoAgentProfile)
	assert.Len(t, db.rows, 1)
}

func TestAgentProfiles_SetAgentProfileEnabled_SwitchesOwnAndBuiltInOnes(t *testing.T) {
	ctx := graphSessionContext("settings.profiles.edit")
	db := &agentProfilesDB{}
	mutation := agentProfileResolver(db).Mutation()
	_, err := mutation.CreateAgentProfile(ctx, agentProfileInput("mine"))
	require.NoError(t, err)

	own, err := mutation.SetAgentProfileEnabled(ctx, "mine", false)
	require.NoError(t, err)
	assert.False(t, own.Enabled)
	assert.False(t, db.rows[0].Enabled)

	builtin, err := mutation.SetAgentProfileEnabled(ctx, "recon", false)
	require.NoError(t, err)
	assert.False(t, builtin.Enabled)
	assert.Equal(t, []database.AgentProfileState{{UserID: 1, Key: "recon", Enabled: false}}, db.states)

	_, err = mutation.SetAgentProfileEnabled(ctx, "universal", false)
	assert.ErrorContains(t, err, "cannot be switched off")
	_, err = mutation.SetAgentProfileEnabled(ctx, "nothing", true)
	assert.ErrorIs(t, err, errNoAgentProfile)
}

func TestAgentProfiles_Resolvers_AskForTheProfilePrivileges(t *testing.T) {
	db := &agentProfilesDB{}
	r := agentProfileResolver(db)
	viewer := graphSessionContext("settings.profiles.view")

	for name, call := range map[string]func(context.Context) error{
		"create": func(ctx context.Context) error {
			_, err := r.Mutation().CreateAgentProfile(ctx, agentProfileInput("mine"))
			return err
		},
		"update": func(ctx context.Context) error {
			_, err := r.Mutation().UpdateAgentProfile(ctx, "mine", agentProfileInput("mine"))
			return err
		},
		"switch": func(ctx context.Context) error {
			_, err := r.Mutation().SetAgentProfileEnabled(ctx, "recon", false)
			return err
		},
		"delete": func(ctx context.Context) error {
			_, err := r.Mutation().DeleteAgentProfile(ctx, "mine")
			return err
		},
		"import": func(ctx context.Context) error {
			_, err := r.Mutation().ImportAgentProfile(ctx, "x")
			return err
		},
		"list": func(ctx context.Context) error {
			_, err := r.Query().AgentProfiles(ctx)
			return err
		},
		"tools": func(ctx context.Context) error {
			_, err := r.Query().AgentProfileTools(ctx)
			return err
		},
		"export": func(ctx context.Context) error {
			_, err := r.Query().AgentProfileFile(ctx, "recon", nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := viewer
			if name == "list" || name == "tools" || name == "export" {
				ctx = graphSessionContext("settings.profiles.edit")
			}

			assert.ErrorIs(t, call(ctx), ErrForbidden)
		})
	}
	assert.Empty(t, db.rows)
	assert.Empty(t, db.states)
}
