package runsettings

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intp(n int) *int { return &n }

func presetp(p database.ContextPreset) *database.ContextPreset { return &p }

type flowStub struct {
	flow database.Flow
	err  error
}

func (s flowStub) GetFlow(context.Context, int64) (database.Flow, error) { return s.flow, s.err }

var installed = &config.Config{
	AgentTimeBudgetSeconds: 600, AgentSubtasksPerTask: 20,
	AgentConcurrentSubagents: 2, AgentContextPreset: "compact", AgentVerifyResults: true,
}

func TestRunsettings_Installation_FallsBackToBuiltInValues(t *testing.T) {
	assert.Equal(t, Settings{SubtasksPerTask: 15, ContextPreset: "balanced"}, Installation(nil))
	assert.Equal(t, Settings{SubtasksPerTask: 15, ContextPreset: "balanced"},
		Installation(&config.Config{AgentContextPreset: "huge"}))
	assert.Equal(t, Settings{600, 20, 2, "compact", true}, Installation(installed))
}

func TestRunsettings_ForFlow_PutsTheOwnersValuesOverTheInstallations(t *testing.T) {
	flow := database.Flow{
		TimeBudgetSeconds: sql.NullInt32{Int32: 0, Valid: true},
		ContextPreset:     database.NullContextPreset{ContextPreset: "extended", Valid: true},
		VerifyResults:     sql.NullBool{Bool: false, Valid: true},
	}

	settings, err := ForFlow(t.Context(), flowStub{flow: flow}, installed, 1)

	require.NoError(t, err)
	assert.Equal(t, Settings{0, 20, 2, "extended", false}, settings)

	gone := errors.New("gone")
	settings, err = ForFlow(t.Context(), flowStub{err: gone}, installed, 1)
	assert.ErrorIs(t, err, gone)
	assert.Equal(t, Settings{600, 20, 2, "compact", true}, settings)
}

func TestRunsettings_OverridesValidate_HoldsEveryValueToItsBounds(t *testing.T) {
	tests := []struct {
		name      string
		overrides Overrides
		wantErr   string
	}{
		{name: "nothing set", overrides: Overrides{}},
		{name: "the lowest values", overrides: Overrides{intp(0), intp(1), intp(0), presetp("compact"), nil}},
		{name: "the highest values", overrides: Overrides{intp(2592000), intp(50), intp(8), presetp("extended"), nil}},
		{name: "negative budget", overrides: Overrides{TimeBudgetSeconds: intp(-1)}, wantErr: "time budget"},
		{name: "budget past 30 days", overrides: Overrides{TimeBudgetSeconds: intp(2592001)}, wantErr: "time budget"},
		{name: "no subtasks", overrides: Overrides{SubtasksPerTask: intp(0)}, wantErr: "subtasks per task"},
		{name: "too many subtasks", overrides: Overrides{SubtasksPerTask: intp(51)}, wantErr: "subtasks per task"},
		{name: "too many sub-agents", overrides: Overrides{ConcurrentSubagents: intp(9)}, wantErr: "sub-agents"},
		{name: "unknown preset", overrides: Overrides{ContextPreset: presetp("huge")}, wantErr: "context preset"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.overrides.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestRunsettings_ValidateInstallation_RejectsValuesOutOfRange(t *testing.T) {
	assert.NoError(t, ValidateInstallation(installed))
	assert.ErrorIs(t, ValidateInstallation(&config.Config{AgentSubtasksPerTask: 99}), ErrInvalid)
}

func TestRunsettings_Columns_StoresUnsetValuesAsNull(t *testing.T) {
	off := false
	columns := Overrides{SubtasksPerTask: intp(7)}.Columns()

	assert.Equal(t, sql.NullInt32{Int32: 7, Valid: true}, columns.SubtasksPerTask)
	assert.False(t, columns.TimeBudgetSeconds.Valid)
	assert.False(t, columns.ConcurrentSubagents.Valid)
	assert.False(t, columns.ContextPreset.Valid)
	assert.False(t, columns.VerifyResults.Valid)
	assert.Equal(t, sql.NullBool{Bool: false, Valid: true}, Overrides{VerifyResults: &off}.Columns().VerifyResults)
}
