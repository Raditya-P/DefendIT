// Package runsettings holds the values that bound how a flow runs: what the installation sets,
// what the owner of a flow sets over it, and what follows from the two.
package runsettings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"defendit/pkg/config"
	"defendit/pkg/database"
)

const (
	DefaultTimeBudgetSeconds   = 10800
	DefaultSubtasksPerTask     = 15
	DefaultConcurrentSubagents = 3

	MaxTimeBudgetSeconds   = 30 * 24 * 60 * 60
	MaxSubtasksPerTask     = 50
	MaxConcurrentSubagents = 8
)

var ErrInvalid = errors.New("invalid run settings")

type Settings struct {
	// TimeBudgetSeconds bounds the work on one task; 0 means no bound.
	TimeBudgetSeconds int
	SubtasksPerTask   int
	// ConcurrentSubagents is 0 when sub-agents do not run side by side.
	ConcurrentSubagents int
	ContextPreset       database.ContextPreset
	// VerifyResults has an agent check the result of every subtask before it counts as done.
	VerifyResults bool
}

// Overrides are the values the owner of a flow has set; nil leaves the installation's.
type Overrides struct {
	TimeBudgetSeconds   *int
	SubtasksPerTask     *int
	ConcurrentSubagents *int
	ContextPreset       *database.ContextPreset
	VerifyResults       *bool
}

// Installation returns the values of the configuration. A nil configuration gives the built-in ones
// without a time budget.
func Installation(cfg *config.Config) Settings {
	settings := Settings{SubtasksPerTask: DefaultSubtasksPerTask, ContextPreset: database.ContextPresetBalanced}
	if cfg == nil {
		return settings
	}
	settings.TimeBudgetSeconds = max(cfg.AgentTimeBudgetSeconds, 0)
	settings.VerifyResults = cfg.AgentVerifyResults
	settings.ConcurrentSubagents = min(max(cfg.AgentConcurrentSubagents, 0), MaxConcurrentSubagents)
	if n := cfg.AgentSubtasksPerTask; n > 0 {
		settings.SubtasksPerTask = min(n, MaxSubtasksPerTask)
	}
	if preset := database.ContextPreset(cfg.AgentContextPreset); validPreset(preset) {
		settings.ContextPreset = preset
	}
	return settings
}

func validPreset(preset database.ContextPreset) bool {
	return slices.Contains([]database.ContextPreset{
		database.ContextPresetCompact, database.ContextPresetBalanced, database.ContextPresetExtended,
	}, preset)
}

func (o Overrides) Validate() error {
	check := func(name string, value *int, low, high int) error {
		if value != nil && (*value < low || *value > high) {
			return fmt.Errorf("%w: %s must be between %d and %d", ErrInvalid, name, low, high)
		}
		return nil
	}
	var preset error
	if o.ContextPreset != nil && !validPreset(*o.ContextPreset) {
		preset = fmt.Errorf("%w: unknown context preset %q", ErrInvalid, *o.ContextPreset)
	}
	return errors.Join(
		check("the time budget in seconds", o.TimeBudgetSeconds, 0, MaxTimeBudgetSeconds),
		check("the number of subtasks per task", o.SubtasksPerTask, 1, MaxSubtasksPerTask),
		check("the number of concurrent sub-agents", o.ConcurrentSubagents, 0, MaxConcurrentSubagents),
		preset,
	)
}

// ValidateInstallation reports a configured value outside its range. An unset preset is allowed.
func ValidateInstallation(cfg *config.Config) error {
	preset := database.ContextPreset(cfg.AgentContextPreset)
	o := Overrides{
		TimeBudgetSeconds:   &cfg.AgentTimeBudgetSeconds,
		SubtasksPerTask:     &cfg.AgentSubtasksPerTask,
		ConcurrentSubagents: &cfg.AgentConcurrentSubagents,
	}
	if preset != "" {
		o.ContextPreset = &preset
	}
	if err := o.Validate(); err != nil {
		return fmt.Errorf("AGENT_TIME_BUDGET_SECONDS, AGENT_SUBTASKS_PER_TASK, "+
			"AGENT_CONCURRENT_SUBAGENTS or AGENT_CONTEXT_PRESET: %w", err)
	}
	return nil
}

// Of returns what the owner of the flow has set.
func Of(flow database.Flow) Overrides {
	number := func(value sql.NullInt32) *int {
		if !value.Valid {
			return nil
		}
		n := int(value.Int32)
		return &n
	}
	o := Overrides{
		TimeBudgetSeconds:   number(flow.TimeBudgetSeconds),
		SubtasksPerTask:     number(flow.SubtasksPerTask),
		ConcurrentSubagents: number(flow.ConcurrentSubagents),
	}
	if flow.ContextPreset.Valid {
		o.ContextPreset = &flow.ContextPreset.ContextPreset
	}
	if flow.VerifyResults.Valid {
		o.VerifyResults = &flow.VerifyResults.Bool
	}
	return o
}

func (o Overrides) Apply(settings Settings) Settings {
	if o.TimeBudgetSeconds != nil {
		settings.TimeBudgetSeconds = *o.TimeBudgetSeconds
	}
	if o.SubtasksPerTask != nil {
		settings.SubtasksPerTask = *o.SubtasksPerTask
	}
	if o.ConcurrentSubagents != nil {
		settings.ConcurrentSubagents = *o.ConcurrentSubagents
	}
	if o.ContextPreset != nil {
		settings.ContextPreset = *o.ContextPreset
	}
	if o.VerifyResults != nil {
		settings.VerifyResults = *o.VerifyResults
	}
	return settings
}

// Columns returns the overrides as the columns of a flow.
func (o Overrides) Columns() database.UpdateFlowRunSettingsParams {
	number := func(value *int) sql.NullInt32 {
		if value == nil {
			return sql.NullInt32{}
		}
		return sql.NullInt32{Int32: int32(*value), Valid: true}
	}
	columns := database.UpdateFlowRunSettingsParams{
		TimeBudgetSeconds:   number(o.TimeBudgetSeconds),
		SubtasksPerTask:     number(o.SubtasksPerTask),
		ConcurrentSubagents: number(o.ConcurrentSubagents),
	}
	if o.ContextPreset != nil {
		columns.ContextPreset = database.NullContextPreset{ContextPreset: *o.ContextPreset, Valid: true}
	}
	if o.VerifyResults != nil {
		columns.VerifyResults = sql.NullBool{Bool: *o.VerifyResults, Valid: true}
	}
	return columns
}

type flowReader interface {
	GetFlow(ctx context.Context, id int64) (database.Flow, error)
}

// ForFlow returns the settings a flow runs with now. It reads the flow every time, so that a
// change counts from the next step. When the flow cannot be read it returns the installation's
// values with the error.
func ForFlow(ctx context.Context, db flowReader, cfg *config.Config, flowID int64) (Settings, error) {
	flow, err := db.GetFlow(ctx, flowID)
	if err != nil {
		return Installation(cfg), fmt.Errorf("failed to read the run settings of flow %d: %w", flowID, err)
	}
	return Of(flow).Apply(Installation(cfg)), nil
}
