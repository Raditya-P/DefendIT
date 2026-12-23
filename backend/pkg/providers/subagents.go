package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"defendit/pkg/cast"
	"defendit/pkg/csum"
	"defendit/pkg/database"
	"defendit/pkg/docker"
	obs "defendit/pkg/observability"
	"defendit/pkg/observability/langfuse"
	"defendit/pkg/profiles"
	"defendit/pkg/templates"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

const (
	subagentsFolder = "subagents"
	// The answer of run_subagents stays below the size at which tool results get summarized; the
	// reserve is for the headings and the notes about cut sections.
	subagentsAnswerBudget = tools.DefaultResultSizeLimit - 4*1024
	maxSubagentFailure    = 1000
	subagentLogTimeout    = 10 * time.Second
)

type subagentOutcome struct {
	name, profile string
	// failed means the sub-agent ended without handing in a result; result then says why.
	failed  bool
	success bool
	result  string
}

// subagentsConfig offers run_subagents to the agent of a subtask, unless the flow runs none.
func (fp *flowProvider) subagentsConfig(
	ctx context.Context,
	taskID, subtaskID int64,
	caller profiles.Profile,
) *tools.SubagentsConfig {
	parallel := fp.runSettings(ctx).ConcurrentSubagents
	if parallel <= 0 {
		return nil
	}
	return &tools.SubagentsConfig{
		Handler:  fp.runSubagentsHandler(taskID, subtaskID, caller),
		Allowed:  caller.Subagents,
		Parallel: parallel,
	}
}

func (fp *flowProvider) runSubagentsHandler(taskID, subtaskID int64, caller profiles.Profile) tools.ExecutorHandler {
	return func(ctx context.Context, _ string, args json.RawMessage) (string, error) {
		refuse := func(reason string) (string, error) {
			return "No sub-agent was started: " + reason, nil
		}

		call, err := tools.ParseRunSubagents(args)
		if err != nil {
			return refuse(err.Error())
		}
		// The limit is read once, so a change applies to the next call.
		parallel := fp.runSettings(ctx).ConcurrentSubagents
		if parallel <= 0 {
			return refuse("sub-agents are turned off for this flow, do the work yourself")
		}
		library, err := profiles.Load(ctx, fp.db, fp.userID)
		if err != nil {
			return "", fmt.Errorf("failed to load the agent profiles: %w", err)
		}
		chosen, reason := chooseSubagentProfiles(library, caller.Subagents, call.Agents)
		if reason != "" {
			return refuse(reason)
		}

		outcomes := make([]subagentOutcome, len(call.Agents))
		slots := make(chan struct{}, parallel)
		var running sync.WaitGroup
		for i, assignment := range call.Agents {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
			}
			if ctx.Err() != nil {
				break
			}
			running.Add(1)
			go func() {
				defer running.Done()
				defer func() { <-slots }()
				outcomes[i] = fp.runSubagent(ctx, taskID, subtaskID, assignment, chosen[i])
			}()
		}
		running.Wait()

		// Only a stopped flow fails the call; a sub-agent that failed has its section.
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("the sub-agents were stopped: %w", err)
		}
		return formatSubagents(outcomes, restOfSubagentHint(caller.Tools)), nil
	}
}

// chooseSubagentProfiles resolves the profile of every assignment, or says why none may start.
func chooseSubagentProfiles(
	library profiles.Library,
	allowed []string,
	assignments []tools.SubagentAssignment,
) ([]profiles.Profile, string) {
	offered := tools.AllowedSubagentProfiles(library, allowed)
	keys := make([]string, len(offered))
	for i, entry := range offered {
		keys[i] = entry.Key
	}

	chosen := make([]profiles.Profile, len(assignments))
	for i, assignment := range assignments {
		key := strings.ToLower(strings.TrimSpace(assignment.Profile.String()))
		at := slices.Index(keys, key)
		if at >= 0 {
			chosen[i] = offered[at].Profile
			continue
		}
		reason := "there is no agent profile with this key, or it is switched off"
		if _, ok := library.Get(key); ok {
			reason = "your profile does not allow sub-agents with it"
		}
		return nil, fmt.Sprintf("agent %q asks for the profile %q: %s. The profiles you can start are: %s.",
			assignment.Name.String(), key, reason, strings.Join(keys, ", "))
	}
	return chosen, ""
}

// runSubagent works through one assignment on a chain of its own. Whatever goes wrong is told in
// the outcome, so that the sub-agents beside it carry on.
func (fp *flowProvider) runSubagent(
	ctx context.Context,
	taskID, subtaskID int64,
	assignment tools.SubagentAssignment,
	profile profiles.Profile,
) subagentOutcome {
	outcome := subagentOutcome{name: assignment.Name.String(), profile: profile.Key}
	task := assignment.Task.String()

	ctx = tools.WithSubagent(ctx, outcome.name)
	ctx = tools.PutAgentContext(ctx, database.MsgchainTypeSubagent)

	result, err := fp.performSubagent(ctx, taskID, subtaskID, outcome.name, task, profile)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).WithFields(enrichLogrusFields(fp.flowID, &taskID, &subtaskID, logrus.Fields{
			"subagent": outcome.name,
			"profile":  profile.Key,
		})).Warn("a sub-agent failed")
		outcome.failed = true
		outcome.result = cutText(err.Error(), maxSubagentFailure)
		if ctx.Err() != nil {
			outcome.result = "stopped before it finished"
		}
	} else {
		outcome.success = result.Success.Bool()
		outcome.result = result.Result
	}

	logged := outcome.result
	if outcome.failed {
		logged = "**Failed:** " + logged
	}
	if agentCtx, ok := tools.GetAgentContext(ctx); ok {
		// A stopped flow still keeps who was working on what.
		logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), subagentLogTimeout)
		defer cancel()
		_, err := fp.putAgentLog(logCtx, agentCtx.ParentAgentType, agentCtx.CurrentAgentType,
			fmt.Sprintf("**%s** (%s)\n\n%s", outcome.name, profile.Title, task), logged, &taskID, &subtaskID)
		if err != nil {
			logrus.WithContext(ctx).WithError(err).Warn("failed to log the work of a sub-agent")
		}
	}
	return outcome
}

func (fp *flowProvider) performSubagent(
	ctx context.Context,
	taskID, subtaskID int64,
	name, task string,
	profile profiles.Profile,
) (tools.SubagentResult, error) {
	var (
		result       tools.SubagentResult
		optAgentType = agentByPreset[profile.Model]
		startTime    = time.Now()
	)

	executionContext, err := fp.getExecutionContext(ctx, &taskID, &subtaskID)
	if err != nil {
		return result, fmt.Errorf("failed to get execution context: %w", err)
	}

	systemPrompt, err := fp.prompter.RenderTemplate(templates.PromptTypeSubagent, map[string]any{
		"SubagentResultToolName":  tools.SubagentResultToolName,
		"TerminalToolName":        tools.TerminalToolName,
		"FileToolName":            tools.FileToolName,
		"SummarizationToolName":   cast.SummarizationToolName,
		"SummarizedContentPrefix": strings.ReplaceAll(csum.SummarizedContentPrefix, "\n", "\\n"),
		"SubagentName":            name,
		"WorkDir": path.Join(docker.WorkFolderPathInContainer, subagentsFolder,
			strconv.FormatInt(subtaskID, 10), name),
		"ProfileTitle":     profile.Title,
		"ProfileRole":      profile.Role,
		"ExecutionContext": executionContext,
		"Cwd":              docker.WorkFolderPathInContainer,
		"ContainerPorts":   fp.getContainerPortsDescription(),
		"DockerImage":      fp.image,
		"Lang":             fp.language,
		"CurrentTime":      getCurrentTime(),
		"ToolPlaceholder":  ToolPlaceholder,
		"UserFiles":        fp.userFilesListing(),
	})
	if err != nil {
		return result, fmt.Errorf("failed to render the system prompt of a sub-agent: %w", err)
	}
	question, err := fp.prompter.RenderTemplate(templates.PromptTypeQuestionSubagent, map[string]any{
		"Question": task,
	})
	if err != nil {
		return result, fmt.Errorf("failed to render the assignment of a sub-agent: %w", err)
	}

	chain := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, withRole(systemPrompt, profile)),
		llms.TextParts(llms.ChatMessageTypeHuman, question),
	}
	blob, err := json.Marshal(chain)
	if err != nil {
		return result, fmt.Errorf("failed to marshal msg chain: %w", err)
	}
	msgChain, err := fp.db.CreateMsgChain(ctx, database.CreateMsgChainParams{
		Type:            database.MsgchainTypeSubagent,
		Model:           fp.Model(optAgentType),
		ModelProvider:   string(fp.Type()),
		Chain:           blob,
		FlowID:          fp.flowID,
		TaskID:          database.Int64ToNullInt64(&taskID),
		SubtaskID:       database.Int64ToNullInt64(&subtaskID),
		DurationSeconds: time.Since(startTime).Seconds(),
	})
	if err != nil {
		return result, fmt.Errorf("failed to create msg chain: %w", err)
	}

	executor, err := fp.subagentExecutor(ctx, taskID, subtaskID, profile,
		func(_ context.Context, _ string, args json.RawMessage) (string, error) {
			var handed tools.SubagentResult
			if err := json.Unmarshal(args, &handed); err != nil {
				return "", fmt.Errorf("failed to unmarshal the result: %w", err)
			}
			if err := handed.Validate(); err != nil {
				return "", fmt.Errorf("failed to unmarshal the result: %w", err)
			}
			result = handed
			return "result successfully processed", nil
		})
	if err != nil {
		return result, err
	}

	ctx, observation := obs.Observer.NewObservation(ctx)
	agent := observation.Agent(
		langfuse.WithAgentName(fmt.Sprintf("sub-agent %s (%s) for subtask %d", name, profile.Title, subtaskID)),
		langfuse.WithAgentInput(chain),
		langfuse.WithAgentMetadata(langfuse.Metadata{
			"flow_id":      fp.flowID,
			"task_id":      taskID,
			"subtask_id":   subtaskID,
			"msg_chain_id": msgChain.ID,
		}),
	)
	ctx, _ = agent.Observation(ctx)

	ctx = context.WithValue(ctx, profileRunKey{}, profileRun{chainID: msgChain.ID, maxCalls: profile.MaxToolCalls})
	err = fp.performAgentChain(
		ctx, optAgentType, msgChain.ID, &taskID, &subtaskID, chain, executor, fp.chainSummarizer(ctx),
	)
	if err == nil && result.Success == nil {
		err = fmt.Errorf("the chain ended without a result")
	}
	if err != nil {
		return result, wrapErrorEndAgentSpan(ctx, agent, "the sub-agent did not finish", err)
	}
	agent.End(langfuse.WithAgentOutput(result.Result))
	return result, nil
}

func (fp *flowProvider) subagentExecutor(
	ctx context.Context,
	taskID, subtaskID int64,
	profile profiles.Profile,
	result tools.ExecutorHandler,
) (tools.ContextToolsExecutor, error) {
	cfg := tools.SubagentExecutorConfig{
		TaskID:     taskID,
		SubtaskID:  subtaskID,
		Tools:      profile.Tools,
		Result:     result,
		Summarizer: fp.GetSummarizeResultHandler(&taskID, &subtaskID),
	}
	for name, handler := range map[string]struct {
		into *tools.ExecutorHandler
		make func(context.Context, *int64, *int64) (tools.ExecutorHandler, error)
	}{
		tools.AdviceToolName:      {&cfg.Adviser, fp.GetAskAdviceHandler},
		tools.CoderToolName:       {&cfg.Coder, fp.GetCoderHandler},
		tools.MaintenanceToolName: {&cfg.Installer, fp.GetInstallerHandler},
		tools.MemoristToolName:    {&cfg.Memorist, fp.GetMemoristHandler},
		tools.PentesterToolName:   {&cfg.Pentester, fp.GetPentesterHandler},
		tools.SearchToolName:      {&cfg.Searcher, fp.GetSubtaskSearcherHandler},
	} {
		if !slices.Contains(profile.Tools, name) {
			continue
		}
		made, err := handler.make(ctx, &taskID, &subtaskID)
		if err != nil {
			return nil, fmt.Errorf("failed to get the %s handler: %w", name, err)
		}
		*handler.into = made
	}

	executor, err := fp.executor.GetSubagentExecutor(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get the sub-agent executor: %w", err)
	}
	return executor, nil
}

// restOfSubagentHint says where the caller finds the part of a result that did not fit.
func restOfSubagentHint(callerTools []string) string {
	switch {
	case slices.Contains(callerTools, tools.ReadToolCallToolName):
		return fmt.Sprintf("%s with tool %q finds the call that handed it in, and %s reads it whole",
			tools.SearchToolCallsToolName, tools.SubagentResultToolName, tools.ReadToolCallToolName)
	case slices.Contains(callerTools, tools.MemoristToolName):
		return fmt.Sprintf("the %s can read the recorded %q call of this sub-agent",
			tools.MemoristToolName, tools.SubagentResultToolName)
	default:
		return "the whole text is in the agent log of the flow"
	}
}

// formatSubagents gives one section per sub-agent in the order they were asked for. What fits of
// the results is shared out so that short ones are whole and long ones get the same room.
func formatSubagents(outcomes []subagentOutcome, restHint string) string {
	order := make([]int, len(outcomes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return len(outcomes[a].result) - len(outcomes[b].result) })

	room := make([]int, len(outcomes))
	left := subagentsAnswerBudget
	succeeded := 0
	for n, i := range order {
		room[i] = min(len(outcomes[i].result), left/(len(order)-n))
		left -= room[i]
		if outcomes[i].success {
			succeeded++
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "%d of %d sub-agents succeeded.\n", succeeded, len(outcomes))
	for i, outcome := range outcomes {
		state := "did not reach its objective"
		switch {
		case outcome.failed:
			state = "failed"
		case outcome.success:
			state = "succeeded"
		}
		body := cutText(outcome.result, room[i])
		fmt.Fprintf(&out, "\n## %s (%s): %s\n\n%s\n", outcome.name, outcome.profile, state, body)
		if len(body) < len(outcome.result) {
			fmt.Fprintf(&out, "\n[cut after %d of %d bytes; %s]\n", len(body), len(outcome.result), restHint)
		}
	}
	return out.String()
}

// cutText keeps at most limit bytes, and no part of a character.
func cutText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
