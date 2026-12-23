package providers

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"defendit/pkg/csum"
	"defendit/pkg/database"
	"defendit/pkg/runsettings"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

const (
	// previousTasksLimit bounds the input and result of the earlier tasks of a flow together: every
	// prompt of a planner and of a reporter carries all of them.
	previousTasksLimit   = 64 * 1024
	previousTaskMinShare = 512
)

// runSettings is read each time, so that a change by the owner counts from the next step.
func (fp *flowProvider) runSettings(ctx context.Context) runsettings.Settings {
	settings, err := runsettings.ForFlow(ctx, fp.db, fp.cfg, fp.flowID)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("using the run settings of the installation")
	}
	return settings
}

// summarizerFor picks the summarizer of the flow's context preset. Without presets it is fallback.
func (fp *flowProvider) summarizerFor(
	ctx context.Context,
	presets map[database.ContextPreset]csum.Summarizer,
	fallback csum.Summarizer,
) csum.Summarizer {
	if len(presets) == 0 {
		return fallback
	}
	if summarizer, ok := presets[fp.runSettings(ctx).ContextPreset]; ok {
		return summarizer
	}
	return fallback
}

func (fp *flowProvider) chainSummarizer(ctx context.Context) csum.Summarizer {
	return fp.summarizerFor(ctx, fp.summarizerPresets, fp.summarizer)
}

// timeLeft is what a planner is told about the budget of a task; empty without one.
func timeLeft(settings runsettings.Settings, task database.Task) string {
	if settings.TimeBudgetSeconds <= 0 {
		return ""
	}
	return runsettings.FormatDuration(settings.TimeBudgetSeconds - int(task.WorkSeconds))
}

// budgetNotice returns what the agent of a chain has to hear about the time budget of its task, and
// an empty string when there is nothing new. The chain itself remembers what was said, so that a
// restart does not repeat it.
func (fp *flowProvider) budgetNotice(
	ctx context.Context,
	chainID int64,
	taskID *int64,
	chain []llms.MessageContent,
) string {
	if taskID == nil {
		return ""
	}
	budget := fp.runSettings(ctx).TimeBudgetSeconds
	if budget <= 0 {
		return ""
	}
	task, err := fp.db.GetTask(ctx, *taskID)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to read the time a task has used")
		return ""
	}
	level := runsettings.BudgetLevel(task.WorkSeconds, budget)
	if level == 0 {
		return ""
	}
	if said, ok := fp.budgetSaid.Load(chainID); ok && said.(int) >= level {
		return ""
	}
	fp.budgetSaid.Store(chainID, level)
	if chainHolds(chain, runsettings.BudgetMarker(level)) {
		return ""
	}
	return runsettings.BudgetNotice(level, budget)
}

func chainHolds(chain []llms.MessageContent, text string) bool {
	for _, message := range chain {
		if message.Role != llms.ChatMessageTypeTool {
			continue
		}
		for _, part := range message.Parts {
			if response, ok := part.(llms.ToolCallResponse); ok && strings.Contains(response.Content, text) {
				return true
			}
		}
	}
	return false
}

// boundPreviousTasks shortens the earlier tasks once they are too long together, each to an equal
// share, so that a flow with many tasks still fits into a prompt.
func boundPreviousTasks(tasks []database.Task) []database.Task {
	total := 0
	for _, task := range tasks {
		total += len(task.Input) + len(task.Result)
	}
	if total <= previousTasksLimit {
		return tasks
	}

	share := max(previousTasksLimit/len(tasks), previousTaskMinShare) / 2
	cut := func(text string) string {
		if len(text) <= share {
			return text
		}
		end := share
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		return text[:end] + textTruncateMessage
	}
	bounded := make([]database.Task, len(tasks))
	for i, task := range tasks {
		task.Input, task.Result = cut(task.Input), cut(task.Result)
		bounded[i] = task
	}
	return bounded
}

// ParallelTools is what an executor implements to have calls of one answer run at once.
type ParallelTools interface {
	// ParallelSafe reports that the call only reads, so that it can run beside its neighbours.
	ParallelSafe(name string, args json.RawMessage) bool
}
