package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"defendit/pkg/database"

	"github.com/sirupsen/logrus"
)

// Bounds of what a follow-up task's plan is told about the work before it.
const (
	maxTasksBytes        = 24 * 1024
	minTaskFieldBytes    = 160
	maxPreviousFindings  = 30
	maxPreviousCalls     = 15
	maxPreviousFiles     = 30
	minLongCallSeconds   = 30
	maxPreviousLineBytes = 200
	maxPreviousWorkBytes = 8 * 1024
)

// compactTasks shortens inputs and results so that all of them together stay within
// maxTasksBytes, whatever the number of tasks up to fifty.
func compactTasks(tasks []database.Task) []database.Task {
	total := 0
	for _, task := range tasks {
		total += len(task.Input) + len(task.Result)
	}
	if total <= maxTasksBytes {
		return tasks
	}

	limit := max(maxTasksBytes/(2*len(tasks)), minTaskFieldBytes)
	compact := slices.Clone(tasks)
	for i := range compact {
		compact[i].Input = clipText(compact[i].Input, limit)
		compact[i].Result = clipText(compact[i].Result, limit)
	}
	return compact
}

func clipText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "… [shortened]"
}

// previousWork lists what the flow already has: its findings, the tool calls that ran long and
// the files that were written. No model is involved, and a part that cannot be read is left out.
func (fp *flowProvider) previousWork(ctx context.Context) string {
	logger := logrus.WithContext(ctx).WithField("flow_id", fp.flowID)
	var out strings.Builder
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		out.WriteString(title + ":\n")
		for _, line := range lines {
			line = "- " + clipText(strings.Join(strings.Fields(line), " "), maxPreviousLineBytes) + "\n"
			if out.Len()+len(line) > maxPreviousWorkBytes {
				return
			}
			out.WriteString(line)
		}
	}

	findings, err := fp.db.GetFlowFindings(ctx, fp.flowID)
	if err != nil {
		logger.WithError(err).Warn("failed to list findings for the next plan")
	}
	var lines []string
	for _, finding := range findings[:min(len(findings), maxPreviousFindings)] {
		lines = append(lines, fmt.Sprintf("[%s] %s @ %s", finding.Severity, finding.Title, finding.Target))
	}
	section("Recorded findings", lines)

	calls, err := fp.db.GetFlowLongestToolcalls(ctx, database.GetFlowLongestToolcallsParams{
		FlowID: fp.flowID, MinSeconds: minLongCallSeconds, MaxRows: maxPreviousCalls,
	})
	if err != nil {
		logger.WithError(err).Warn("failed to list long tool calls for the next plan")
	}
	lines = nil
	for _, call := range calls {
		lines = append(lines, fmt.Sprintf("#%d %s ran %.0fs, %s: %s",
			call.ID, call.Name, call.DurationSeconds, call.Status, callSubject(call.Args)))
	}
	section("Tool calls that took long", lines)

	files, err := fp.db.GetFlowWrittenFiles(ctx, database.GetFlowWrittenFilesParams{
		FlowID: fp.flowID, MaxRows: maxPreviousFiles,
	})
	if err != nil {
		logger.WithError(err).Warn("failed to list written files for the next plan")
	}
	section("Files written", files)

	return strings.TrimSpace(out.String())
}

// callSubject is what a call acted on: its command, address or else all its arguments.
func callSubject(args json.RawMessage) string {
	var values map[string]any
	if err := json.Unmarshal(args, &values); err != nil {
		return string(args)
	}
	for _, key := range []string{"input", "url"} {
		if text, ok := values[key].(string); ok && text != "" {
			return text
		}
	}
	delete(values, "message")
	rest, err := json.Marshal(values)
	if err != nil {
		return string(args)
	}
	return string(rest)
}
