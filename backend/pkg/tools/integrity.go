package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"defendit/pkg/database"
	"defendit/pkg/integrity"

	"github.com/sirupsen/logrus"
)

const (
	integrityMemories = 128
	// What is read back from a flow's records after a restart.
	integrityStoredCalls = 500
	integrityStoredBytes = 8 << 20
)

// sharedIntegrityMemories lets a flow and its assistants vouch for the same values.
var sharedIntegrityMemories = integrity.NewRegistry(integrityMemories)

// integrityGuard compares what an agent is about to act on with what the flow has seen.
type integrityGuard struct {
	db    database.Querier
	flows *integrity.Registry
}

// memory returns the flow's values, brought up to date with what the user has written.
func (g *integrityGuard) memory(ctx context.Context, flowID int64) *integrity.Memory {
	memory := g.flows.Flow(flowID)
	memory.Sync(func(cursor *integrity.Cursor) {
		logger := logrus.WithContext(ctx).WithField("flow_id", flowID)

		if !cursor.Loaded {
			if err := g.loadOutputs(ctx, flowID, memory); err != nil {
				logger.WithError(err).Warn("failed to load the flow's tool output for the integrity check")
			} else {
				cursor.Loaded = true
			}
		}

		messages, err := g.db.GetFlowUserMessages(ctx, database.GetFlowUserMessagesParams{
			FlowID: flowID, AfterID: cursor.LastMessageID,
		})
		if err != nil {
			logger.WithError(err).Warn("failed to load the user's messages for the integrity check")
		}
		for _, message := range messages {
			memory.Learn(message.Message)
			cursor.LastMessageID = message.ID
		}

		inputs, err := g.db.GetFlowAssistantInputs(ctx, database.GetFlowAssistantInputsParams{
			FlowID: flowID, AfterID: cursor.LastAssistantLogID,
		})
		if err != nil {
			logger.WithError(err).Warn("failed to load the user's messages for the integrity check")
		}
		for _, input := range inputs {
			memory.Learn(input.Message)
			cursor.LastAssistantLogID = input.ID
		}
	})
	return memory
}

// loadOutputs reads the newest output of the flow, oldest first so that the newest is kept longest.
func (g *integrityGuard) loadOutputs(ctx context.Context, flowID int64, memory *integrity.Memory) error {
	calls, err := g.db.GetFlowRawToolOutputs(ctx, database.GetFlowRawToolOutputsParams{
		FlowID: flowID, MaxRows: integrityStoredCalls,
	})
	if err != nil {
		return fmt.Errorf("failed to get tool calls: %w", err)
	}
	terminal, err := g.db.GetFlowTerminalOutputs(ctx, database.GetFlowTerminalOutputsParams{
		FlowID: flowID, MaxRows: integrityStoredCalls,
	})
	if err != nil {
		return fmt.Errorf("failed to get terminal logs: %w", err)
	}

	budget := integrityStoredBytes
	for i := 0; i < len(calls) && budget > 0; i++ {
		budget -= len(calls[i].Result)
		calls[i].Result = calls[i].Result[:min(len(calls[i].Result), max(budget+len(calls[i].Result), 0))]
	}
	for i := len(calls) - 1; i >= 0; i-- {
		memory.LearnOutput(argumentText(calls[i].Args), calls[i].Result)
	}

	budget = integrityStoredBytes
	newest := 0
	for ; newest < len(terminal) && budget > 0; newest++ {
		budget -= len(terminal[newest])
	}
	for i := newest - 1; i >= 0; i-- {
		memory.Learn(terminal[i])
	}
	return nil
}

// holds reports whether a doubted value stops the call. Searches and memory reads harm nothing
// with a wrong value.
func holds(name string) bool {
	switch name {
	case TerminalToolName, FileToolName, BrowserToolName, RecordFindingToolName, RecordAttackFactsToolName,
		BrowserReadToolName, BrowserActionToolName, BrowserTabToolName, BrowserBatchToolName:
		return true
	}
	return isMCPTool(name)
}

// checkedText is what the values of a call are looked for in. Of the live browser these are the addresses
// and scripts alone: what is typed into a page may be a password, and a held call is shown in the messages.
func checkedText(name string, args json.RawMessage) string {
	if !slices.Contains(liveBrowserToolNames, name) {
		return argumentText(args)
	}
	var call struct {
		BrowserStep
		Steps []BrowserStep `json:"steps"`
	}
	if err := json.Unmarshal(args, &call); err != nil {
		return ""
	}
	var text strings.Builder
	for _, step := range append(call.Steps, call.BrowserStep) {
		text.WriteString(step.URL.String() + "\n" + step.Script.String() + "\n")
	}
	return text.String()
}

// hold returns what to answer instead of running the call, or "" to run it.
func (g *integrityGuard) hold(ctx context.Context, flowID int64, name string, args json.RawMessage) (string, []integrity.Doubt) {
	if !holds(name) {
		return "", nil
	}
	memory := g.memory(ctx, flowID)
	// A script or a note may name "<target>" on purpose; a command or a request may not.
	doubts := memory.Check(checkedText(name, args), integrity.Options{
		Placeholders: name != FileToolName && name != RecordFindingToolName && name != RecordAttackFactsToolName,
	})
	if len(doubts) == 0 || memory.Confirm(name+"\n"+canonicalArguments(args), doubts) {
		return "", nil
	}

	return "The call was NOT run, because a value in it looks wrong:\n\n" + integrity.Describe(doubts) +
		"\nCheck each value against what the user wrote or what a tool printed. " +
		"If it is wrong, correct it and call again. If it is right as written, " +
		"repeat exactly the same call and it will run.", doubts
}

// learn takes in the output of a call that ran.
func (g *integrityGuard) learn(ctx context.Context, flowID int64, name string, args json.RawMessage, result string) {
	switch {
	case name == TerminalToolName || name == FileToolName || name == BrowserToolName || isMCPTool(name) ||
		slices.Contains(liveBrowserToolNames, name):
		g.memory(ctx, flowID).LearnOutput(argumentText(args), result)
	case GetToolType(name) == SearchNetworkToolType:
		g.memory(ctx, flowID).See(result)
	}
}

// note returns text naming the doubtful values of what one agent hands to another, or "".
func (g *integrityGuard) note(ctx context.Context, flowID int64, text string) string {
	doubts := g.memory(ctx, flowID).Check(text, integrity.Options{Placeholders: true})
	if len(doubts) == 0 {
		return ""
	}
	return "\n\n[Data integrity note: check these values before relying on them]\n" + integrity.Describe(doubts)
}

// handoffField names the argument that carries an agent's words to another one, or "".
func handoffField(name string) string {
	switch {
	case name == FinalyToolName:
		return "result"
	case GetToolType(name) == AgentToolType:
		return "question"
	}
	return ""
}

// annotate adds the note on the arguments of a hand-over to the field the receiver reads.
func (g *integrityGuard) annotate(ctx context.Context, flowID int64, name string, args json.RawMessage) json.RawMessage {
	field := handoffField(name)
	if field == "" {
		return args
	}
	note := g.note(ctx, flowID, argumentText(args))
	if note == "" {
		return args
	}
	var values map[string]any
	if err := json.Unmarshal(args, &values); err != nil {
		return args
	}
	text, ok := values[field].(string)
	if !ok {
		return args
	}
	values[field] = text + note
	annotated, err := json.Marshal(values)
	if err != nil {
		return args
	}
	return annotated
}

// argumentText joins the strings a call would act on, leaving out the running commentary.
func argumentText(args json.RawMessage) string {
	var values any
	if err := json.Unmarshal(args, &values); err != nil {
		return string(args)
	}
	var out strings.Builder
	var walk func(value any)
	walk = func(value any) {
		switch v := value.(type) {
		case string:
			out.WriteString(v)
			out.WriteByte('\n')
		case []any:
			for _, item := range v {
				walk(item)
			}
		case map[string]any:
			for _, key := range slices.Sorted(maps.Keys(v)) {
				if key != "message" {
					walk(v[key])
				}
			}
		}
	}
	walk(values)
	return out.String()
}

// canonicalArguments is what makes two calls the same: a model rewrites its commentary.
func canonicalArguments(args json.RawMessage) string {
	var values map[string]any
	if err := json.Unmarshal(args, &values); err != nil {
		return string(args)
	}
	delete(values, "message")
	canonical, err := json.Marshal(values)
	if err != nil {
		return string(args)
	}
	return string(canonical)
}
