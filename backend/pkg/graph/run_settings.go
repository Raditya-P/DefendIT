package graph

import (
	"context"
	"database/sql"
	"errors"

	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/database/converter"
	"defendit/pkg/graph/model"
	"defendit/pkg/runsettings"
)

func runSettingsOverrides(input *model.RunSettingsInput) (runsettings.Overrides, error) {
	if input == nil {
		return runsettings.Overrides{}, nil
	}
	overrides := runsettings.Overrides{
		TimeBudgetSeconds:   input.TimeBudgetSeconds,
		SubtasksPerTask:     input.SubtasksPerTask,
		ConcurrentSubagents: input.ConcurrentSubagents,
		VerifyResults:       input.VerifyResults,
	}
	if input.ContextPreset != nil {
		preset := database.ContextPreset(*input.ContextPreset)
		overrides.ContextPreset = &preset
	}
	return overrides, overrides.Validate()
}

func runSettingsOptions(input *model.RunSettingsInput) ([]controller.FlowOption, error) {
	overrides, err := runSettingsOverrides(input)
	if err != nil || input == nil {
		return nil, err
	}
	return []controller.FlowOption{controller.WithRunSettings(overrides)}, nil
}

// flowRunSettings answers for a flow the caller has already been allowed to see. A deleted flow has
// nothing of its own to read, so it shows the installation's values.
func (r *Resolver) flowRunSettings(ctx context.Context, flowID int64) (*model.FlowRunSettings, error) {
	flow, err := r.DB.GetFlow(ctx, flowID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return convertFlowRunSettings(runsettings.Installation(r.Config), flow), nil
}

func (r *Resolver) updateFlowRunSettings(
	ctx context.Context, flowID int64, input model.RunSettingsInput,
) (*model.Flow, error) {
	overrides, err := runSettingsOverrides(&input)
	if err != nil {
		return nil, err
	}
	params := overrides.Columns()
	params.ID = flowID
	flow, err := r.DB.UpdateFlowRunSettings(ctx, params)
	if err != nil {
		return nil, err
	}

	var containers []database.Container
	if _, _, err := validatePermission(ctx, "containers.view"); err == nil {
		containers, err = r.DB.GetFlowContainers(ctx, flowID)
		if err != nil {
			return nil, err
		}
	}

	return converter.ConvertFlow(flow, containers), nil
}

func convertRunSettings(settings runsettings.Settings) *model.RunSettings {
	return &model.RunSettings{
		TimeBudgetSeconds:   settings.TimeBudgetSeconds,
		SubtasksPerTask:     settings.SubtasksPerTask,
		ConcurrentSubagents: settings.ConcurrentSubagents,
		ContextPreset:       model.ContextPreset(settings.ContextPreset),
		VerifyResults:       settings.VerifyResults,
	}
}

func convertFlowRunSettings(installation runsettings.Settings, flow database.Flow) *model.FlowRunSettings {
	overrides := runsettings.Of(flow)
	settings := overrides.Apply(installation)
	return &model.FlowRunSettings{
		TimeBudgetSeconds:            settings.TimeBudgetSeconds,
		TimeBudgetIsDefault:          overrides.TimeBudgetSeconds == nil,
		SubtasksPerTask:              settings.SubtasksPerTask,
		SubtasksPerTaskIsDefault:     overrides.SubtasksPerTask == nil,
		ConcurrentSubagents:          settings.ConcurrentSubagents,
		ConcurrentSubagentsIsDefault: overrides.ConcurrentSubagents == nil,
		ContextPreset:                model.ContextPreset(settings.ContextPreset),
		ContextPresetIsDefault:       overrides.ContextPreset == nil,
		VerifyResults:                settings.VerifyResults,
		VerifyResultsIsDefault:       overrides.VerifyResults == nil,
	}
}
