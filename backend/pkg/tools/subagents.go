package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"defendit/pkg/profiles"

	"github.com/vxcontrol/langchaingo/llms"
)

const (
	// MaxSubagentsPerCall bounds one call of run_subagents.
	MaxSubagentsPerCall = 8
	maxSubagentName     = 32
)

// SubagentAssignment is one piece of work handed to a sub-agent.
type SubagentAssignment struct {
	Name    String `json:"name" jsonschema:"required" jsonschema_description:"Short name of this sub-agent, unique in the call: lowercase letters, digits and hyphens, for example web-recon."`
	Profile String `json:"profile" jsonschema:"required" jsonschema_description:"Key of the agent profile it runs with, taken from the list in the description of this function."`
	Task    String `json:"task" jsonschema:"required" jsonschema_description:"What it has to do, on which targets and within which limits, and what to bring back. It sees nothing of your conversation, so include every fact it needs. Always written in English; never translated."`
}

type RunSubagents struct {
	Agents  []SubagentAssignment `json:"agents" jsonschema:"required,minItems=1,maxItems=8" jsonschema_description:"The sub-agents to start, from 1 to 8."`
	Message string               `json:"message" jsonschema:"required,title=Sub-agents message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary on what you split up and why. Written in the engagement language declared by your system prompt."`
}

// SubagentResult is the closing call of a sub-agent.
type SubagentResult struct {
	// Success is a pointer for the reason TaskResult.Success is.
	Success *Bool  `json:"success" jsonschema:"title=Execution result,type=boolean" jsonschema_description:"True if the assignment was carried out and its objective was reached."`
	Result  string `json:"result" jsonschema:"required,title=Sub-agent result" jsonschema_description:"Everything the caller has to know: what was done, what was found with its evidence (commands and the output that proves it), files written, and what is left open. The caller sees nothing else. Always written in English; never translated."`
	Message string `json:"message" jsonschema:"required,title=Sub-agent result message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence recap of the outcome. Written in the engagement language declared by your system prompt."`
}

func (r SubagentResult) Validate() error {
	if r.Success == nil {
		return fmt.Errorf("success is required: state explicitly whether the objective was reached")
	}
	return nil
}

// Validate reports why a call cannot be started. It does not know the profiles.
func (r RunSubagents) Validate() error {
	if len(r.Agents) == 0 || len(r.Agents) > MaxSubagentsPerCall {
		return fmt.Errorf("give from 1 to %d agents, not %d", MaxSubagentsPerCall, len(r.Agents))
	}
	seen := make(map[string]bool, len(r.Agents))
	for i, agent := range r.Agents {
		name := agent.Name.String()
		switch {
		case !validSubagentName(name):
			return fmt.Errorf("agent %d: the name %q must be 1 to %d lowercase letters, digits and hyphens, "+
				"and start with a letter or a digit", i+1, name, maxSubagentName)
		case seen[name]:
			return fmt.Errorf("agent %d: the name %q is used twice", i+1, name)
		case strings.TrimSpace(agent.Task.String()) == "":
			return fmt.Errorf("agent %q: the task is empty", name)
		}
		seen[name] = true
	}
	return nil
}

func validSubagentName(name string) bool {
	if name == "" || len(name) > maxSubagentName || name[0] == '-' {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	})
}

type subagentKey struct{}

// WithSubagent marks everything run with the context as the work of a named sub-agent, which the
// message and terminal logs of the flow then show.
func WithSubagent(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, subagentKey{}, name)
}

// SubagentName is empty outside a sub-agent.
func SubagentName(ctx context.Context) string {
	name, _ := ctx.Value(subagentKey{}).(string)
	return name
}

// SubagentsConfig offers run_subagents to the agent of a subtask.
type SubagentsConfig struct {
	Handler ExecutorHandler
	// Allowed limits the profiles that can be started; empty allows every one that is switched on.
	Allowed []string
	// Parallel is how many run at the same time.
	Parallel int
}

// AllowedSubagentProfiles returns what a caller with the given limit can start.
func AllowedSubagentProfiles(library profiles.Library, allowed []string) []profiles.Entry {
	offered := library.Offered()
	if len(allowed) == 0 {
		return offered
	}
	return slices.DeleteFunc(offered, func(e profiles.Entry) bool { return !slices.Contains(allowed, e.Key) })
}

func (fte *flowToolsExecutor) describeSubagents(ctx context.Context, ce *customExecutor, cfg SubagentsConfig) error {
	library, err := profiles.Load(ctx, fte.db, fte.userID)
	if err != nil {
		return err
	}
	var about strings.Builder
	fmt.Fprintf(&about, " At most %d of them run at the same time; the rest wait. The profiles you can start are:",
		cfg.Parallel)
	offered := AllowedSubagentProfiles(library, cfg.Allowed)
	if len(offered) == 0 {
		about.WriteString(" none, so this function cannot be used.")
	}
	writeProfiles(&about, offered)
	for i := range ce.definitions {
		if ce.definitions[i].Name == RunSubagentsToolName {
			ce.definitions[i].Description += about.String()
		}
	}
	return nil
}

// SubagentExecutorConfig builds the tools of one sub-agent. The delegation handlers serve the
// tools of its profile that hand work to specialists.
type SubagentExecutorConfig struct {
	TaskID     int64
	SubtaskID  int64
	Tools      []string
	Result     ExecutorHandler
	Adviser    ExecutorHandler
	Coder      ExecutorHandler
	Installer  ExecutorHandler
	Memorist   ExecutorHandler
	Pentester  ExecutorHandler
	Searcher   ExecutorHandler
	Summarizer SummarizeHandler
}

// GetSubagentExecutor gives a sub-agent the tools of its profile and the call that ends it. It
// never gets the live browser, further sub-agents, a question to the user or the end of the subtask.
func (fte *flowToolsExecutor) GetSubagentExecutor(cfg SubagentExecutorConfig) (ContextToolsExecutor, error) {
	if cfg.Result == nil {
		return nil, fmt.Errorf("subagent result handler is required")
	}

	ce := &customExecutor{
		userID:      fte.userID,
		flowID:      fte.flowID,
		taskID:      &cfg.TaskID,
		subtaskID:   &cfg.SubtaskID,
		mlp:         fte.mlp,
		tclp:        fte.tclp,
		replacer:    fte.replacer,
		vslp:        fte.vslp,
		db:          fte.db,
		store:       fte.store,
		guard:       fte.guard,
		definitions: []llms.FunctionDefinition{registryDefinitions[SubagentResultToolName]},
		handlers:    map[string]ExecutorHandler{SubagentResultToolName: cfg.Result},
		barriers: map[string]struct{}{
			SubagentResultToolName: {},
		},
		summarizer: cfg.Summarizer,
	}

	names := slices.DeleteFunc(slices.Clone(cfg.Tools), func(name string) bool {
		return name == profiles.ToolLiveBrowser || name == RunSubagentsToolName
	})
	delegates := map[string]ExecutorHandler{
		AdviceToolName:      cfg.Adviser,
		CoderToolName:       cfg.Coder,
		MaintenanceToolName: cfg.Installer,
		MemoristToolName:    cfg.Memorist,
		PentesterToolName:   cfg.Pentester,
		SearchToolName:      cfg.Searcher,
	}
	if err := fte.addProfileTools(context.Background(), ce, names, delegates, cfg.Summarizer); err != nil {
		return nil, err
	}

	return ce, nil
}

// subagentLabel puts the name of the sub-agent in front of a log entry it made.
func subagentLabel(ctx context.Context, text, separator string) string {
	if name := SubagentName(ctx); name != "" {
		return "[" + name + "]" + separator + text
	}
	return text
}

// ParseRunSubagents reads the arguments of a call.
func ParseRunSubagents(args json.RawMessage) (RunSubagents, error) {
	var call RunSubagents
	if err := json.Unmarshal(args, &call); err != nil {
		return RunSubagents{}, fmt.Errorf("failed to read the sub-agents: %w", err)
	}
	return call, call.Validate()
}
