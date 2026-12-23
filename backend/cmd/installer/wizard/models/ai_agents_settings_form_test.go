package models

import (
	"slices"
	"testing"

	"defendit/cmd/installer/checker"
	"defendit/cmd/installer/wizard/styles"
	"defendit/cmd/installer/wizard/window"
)

func TestAIAgentsSettingsForm_BuildForm_ShowsTheMonitorDefaultsWithTheirBounds(t *testing.T) {
	c := controllerOver(t, exampleEnv(t), checker.CheckResult{})
	form := NewAIAgentsSettingsFormModel(c, styles.New(), window.New())
	form.BuildForm()

	for key, want := range map[string]string{
		"execution_monitor_same_tool_limit":  "20 (1-100)",
		"execution_monitor_total_tool_limit": "40 (1-200)",
	} {
		i := slices.IndexFunc(form.GetFormFields(), func(f FormField) bool { return f.Key == key })
		if i < 0 {
			t.Fatalf("the form has no %s box", key)
		}
		if got := form.GetFormFields()[i].Input.Placeholder; got != want {
			t.Errorf("the %s box shows %q, want %q", key, got, want)
		}
	}
}

func TestAIAgentsSettingsForm_HandleSave_KeepsTheMonitorThresholdsWithinTheirBounds(t *testing.T) {
	for _, tc := range []struct {
		name, key, typed, variable, wantErr string
	}{
		{name: "an empty box keeps the default and saves",
			key: "execution_monitor_same_tool_limit", typed: "", variable: "EXECUTION_MONITOR_SAME_TOOL_LIMIT"},
		{name: "the highest same tool threshold is saved",
			key: "execution_monitor_same_tool_limit", typed: "100", variable: "EXECUTION_MONITOR_SAME_TOOL_LIMIT"},
		{name: "a same tool threshold above it is refused",
			key: "execution_monitor_same_tool_limit", typed: "101", variable: "EXECUTION_MONITOR_SAME_TOOL_LIMIT",
			wantErr: "Same Tool Call Threshold must be between 1 and 100"},
		{name: "a same tool threshold of zero is refused",
			key: "execution_monitor_same_tool_limit", typed: "0", variable: "EXECUTION_MONITOR_SAME_TOOL_LIMIT",
			wantErr: "Same Tool Call Threshold must be between 1 and 100"},
		{name: "the highest total threshold is saved",
			key: "execution_monitor_total_tool_limit", typed: "200", variable: "EXECUTION_MONITOR_TOTAL_TOOL_LIMIT"},
		{name: "a total threshold above it is refused",
			key: "execution_monitor_total_tool_limit", typed: "201", variable: "EXECUTION_MONITOR_TOTAL_TOOL_LIMIT",
			wantErr: "Total Tool Call Threshold must be between 1 and 200"},
		{name: "a time budget of zero is saved",
			key: "agent_time_budget_seconds", typed: "0", variable: "AGENT_TIME_BUDGET_SECONDS"},
		{name: "a time budget past 30 days is refused",
			key: "agent_time_budget_seconds", typed: "2592001", variable: "AGENT_TIME_BUDGET_SECONDS",
			wantErr: "Time Budget per Task (seconds) must be between 0 and 2,592,000"},
		{name: "the highest number of subtasks is saved",
			key: "agent_subtasks_per_task", typed: "50", variable: "AGENT_SUBTASKS_PER_TASK"},
		{name: "a number of subtasks above it is refused",
			key: "agent_subtasks_per_task", typed: "51", variable: "AGENT_SUBTASKS_PER_TASK",
			wantErr: "Subtasks per Task must be between 1 and 50"},
		{name: "the highest number of concurrent sub-agents is saved",
			key: "agent_concurrent_subagents", typed: "8", variable: "AGENT_CONCURRENT_SUBAGENTS"},
		{name: "a number of concurrent sub-agents above it is refused",
			key: "agent_concurrent_subagents", typed: "9", variable: "AGENT_CONCURRENT_SUBAGENTS",
			wantErr: "Concurrent Sub-agents must be between 0 and 8"},
		{name: "turning the check of results off is saved",
			key: "agent_verify_results", typed: "false", variable: "AGENT_VERIFY_RESULTS"},
		{name: "a known context preset is saved",
			key: "agent_context_preset", typed: "compact", variable: "AGENT_CONTEXT_PRESET"},
		{name: "an unknown context preset is refused",
			key: "agent_context_preset", typed: "huge", variable: "AGENT_CONTEXT_PRESET",
			wantErr: "invalid context preset: huge (must be one of compact, balanced, extended)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := controllerOver(t, exampleEnv(t), checker.CheckResult{})
			form := NewAIAgentsSettingsFormModel(c, styles.New(), window.New())
			form.BuildForm()

			for i, field := range form.GetFormFields() {
				if field.Key == tc.key {
					form.fields[i].Input.SetValue(tc.typed)
				}
			}

			err := form.HandleSave()
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("HandleSave() = %v, want %q", err, tc.wantErr)
				}
				if got, _ := c.GetVar(tc.variable); got.Value != "" {
					t.Errorf("a refused form saved %s = %q", tc.variable, got.Value)
				}
				return
			}
			if err != nil {
				t.Fatalf("HandleSave() = %v", err)
			}
			if got, _ := c.GetVar(tc.variable); got.Value != tc.typed {
				t.Errorf("%s = %q, want %q", tc.variable, got.Value, tc.typed)
			}
		})
	}
}
