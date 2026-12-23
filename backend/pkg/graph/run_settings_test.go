package graph

import (
	"database/sql"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/graph/model"
	"defendit/pkg/runsettings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunSettings_UpdateFlowRunSettings_StoresForTheOwnerOnly(t *testing.T) {
	seven, preset := 7, model.ContextPresetCompact
	input := model.RunSettingsInput{SubtasksPerTask: &seven, ContextPreset: &preset}

	tests := []struct {
		name    string
		uid     uint64
		perm    string
		wantErr error
	}{
		{name: "the owner", uid: 1, perm: "flows.edit"},
		{name: "an admin", uid: 2, perm: "flows.admin"},
		{name: "another user", uid: 2, perm: "flows.edit", wantErr: ErrForbidden},
		{name: "the owner without the privilege", uid: 1, perm: "flows.view", wantErr: ErrForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &graphDB{flowOwner: 1}

			_, err := graphResolver(db).Mutation().UpdateFlowRunSettings(graphUserContext(tt.uid, tt.perm), 5, input)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, db.settingsWrites)
				return
			}
			require.NoError(t, err)
			require.Len(t, db.settingsWrites, 1)
			assert.Equal(t, database.UpdateFlowRunSettingsParams{
				ID:              5,
				SubtasksPerTask: sql.NullInt32{Int32: 7, Valid: true},
				ContextPreset:   database.NullContextPreset{ContextPreset: "compact", Valid: true},
			}, db.settingsWrites[0])
		})
	}
}

func TestRunSettings_Doors_RefuseValuesOutOfRange(t *testing.T) {
	zero := 0
	input := model.RunSettingsInput{SubtasksPerTask: &zero}
	db := &graphDB{flowOwner: 1}
	flows := &graphFlowCtrl{}
	r := graphResolver(db)
	r.Controller = flows
	r.ProvidersCtrl = graphProvidersCtrl{}

	_, err := r.Mutation().UpdateFlowRunSettings(graphUserContext(1, "flows.edit"), 5, input)
	assert.ErrorIs(t, err, runsettings.ErrInvalid)
	_, err = r.Mutation().CreateFlow(graphUserContext(1, "flows.create"), "openai", "scan", nil, &input)
	assert.ErrorIs(t, err, runsettings.ErrInvalid)
	_, err = r.Mutation().CreateAssistant(
		graphUserContext(1, "assistants.create", "flows.create"), 0, "openai", "scan", false, nil, &input,
	)
	assert.ErrorIs(t, err, runsettings.ErrInvalid)

	assert.Empty(t, db.settingsWrites)
	assert.Empty(t, flows.handedResources, "a flow was created with values that were refused")
}

func TestRunSettings_FlowRunSettings_MarksWhatComesFromTheInstallation(t *testing.T) {
	db := &graphDB{flowOwner: 1, flowSettings: database.Flow{SubtasksPerTask: sql.NullInt32{Int32: 7, Valid: true}}}
	r := graphResolver(db)
	r.Config.AgentTimeBudgetSeconds = 600
	r.Config.AgentVerifyResults = true

	settings, err := r.Flow().RunSettings(graphUserContext(1, "flows.view"), &model.Flow{ID: 5})

	require.NoError(t, err)
	assert.Equal(t, &model.FlowRunSettings{
		TimeBudgetSeconds: 600, TimeBudgetIsDefault: true,
		SubtasksPerTask:              7,
		ConcurrentSubagentsIsDefault: true,
		ContextPreset:                model.ContextPresetBalanced, ContextPresetIsDefault: true,
		VerifyResults: true, VerifyResultsIsDefault: true,
	}, settings)

	defaults, err := r.Query().RunSettingsDefaults(graphUserContext(1, "flows.view"))
	require.NoError(t, err)
	assert.Equal(t, 600, defaults.TimeBudgetSeconds)
	assert.Equal(t, 15, defaults.SubtasksPerTask)

	_, err = r.Query().RunSettingsDefaults(graphUserContext(1))
	assert.ErrorIs(t, err, ErrForbidden)
}
