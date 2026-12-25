package providers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"defendit/pkg/cast"
	"defendit/pkg/csum"
	"defendit/pkg/database"
	"defendit/pkg/docker"
	obs "defendit/pkg/observability"
	"defendit/pkg/observability/langfuse"
	"defendit/pkg/runsettings"
	"defendit/pkg/templates"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

const (
	// maxResultChecks is how often the result of one subtask is checked: once, and once more after
	// the agent has had the chance to repair it.
	maxResultChecks = 2
	// verifierCallLimit is enough to look up the record and to make a few small checks, not to do
	// the work of the subtask again.
	verifierCallLimit = 15
	// reworkIterations is what an agent whose result was sent back has at least left for the repair,
	// so that a check near its limit cannot turn a finished subtask into an exhausted one.
	reworkIterations = 10

	// Bounds of what the verifier is shown, in bytes, and of what its problems add to a result.
	verifierTextLimit    = 16 * 1024
	verifierFindingLimit = 2 * 1024
	verifierFindings     = 30
	verifierProblems     = 10
	verifierProblemLimit = 1024

	repeatedResultAnswer = "Not taken: the result before this one in the same answer was sent back. Repair it first."
)

// checkResult has the verifier look at the result the agent of a subtask claims, if the flow asks
// for that. It returns the result to store, or a *tools.Unfinished error that sends the agent back
// to work. A check that cannot be made lets the result count; only a cancelled run is an error.
func (fp *flowProvider) checkResult(ctx context.Context, taskID, subtaskID int64, claim string) (string, error) {
	settings := fp.runSettings(ctx)
	if !settings.VerifyResults {
		return claim, nil
	}

	logger := logrus.WithContext(ctx).WithFields(enrichLogrusFields(fp.flowID, &taskID, &subtaskID, nil))

	checks, refused, err := fp.previousChecks(ctx, subtaskID)
	var skip string
	switch {
	case err != nil:
		logger.WithError(err).Warn("failed to read the earlier checks of a result")
		skip = "the earlier checks could not be read"
	case checks >= maxResultChecks:
		skip = "it has been checked as often as it may be"
	case fp.timeIsSpent(ctx, taskID, settings):
		skip = "the time budget of the task is used up"
	}

	var verdict *tools.VerificationResult
	if skip == "" {
		var previous []string
		if refused != nil {
			previous = refused.Problems
		}
		verdict, err = fp.performVerifier(ctx, taskID, subtaskID, claim, previous)
		if err != nil {
			obs.LogErrorOrCancel(logger, err, "failed to check the result of a subtask")
			skip = "the check failed"
		}
	}
	// A stopped flow keeps its result unstored, whatever the check came to.
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("the check of the result was interrupted: %w", err)
	}

	switch {
	case skip != "":
		fp.reportCheck(ctx, taskID, subtaskID,
			"**Result check: not done.** The result counts as it is, because "+skip+".")
		if refused != nil {
			claim += unconfirmedNote("The last check, made before this version of the result, found", refused)
		}
		return claim, nil

	case verdict.Accepted.Bool():
		fp.reportCheck(ctx, taskID, subtaskID, "**Result check: accepted.** "+verdict.Summary)
		return claim, nil

	case checks+1 < maxResultChecks:
		fp.reportCheck(ctx, taskID, subtaskID,
			"**Result check: sent back to the agent.** "+verdict.Summary+"\n\n"+problemList(verdict.Problems))
		return "", &tools.Unfinished{Answer: sentBackAnswer(verdict)}
	}

	fp.reportCheck(ctx, taskID, subtaskID, "**Result check: not confirmed.** "+verdict.Summary+"\n\n"+
		problemList(verdict.Problems)+"\n\nThe result is kept with a note.")
	return claim + unconfirmedNote("The check found", verdict), nil
}

// previousChecks counts the verifier chains of the subtask, so that a restart does not start over,
// and returns the newest verdict among them if it was a refusal.
func (fp *flowProvider) previousChecks(ctx context.Context, subtaskID int64) (int, *tools.VerificationResult, error) {
	chains, err := fp.db.GetSubtaskTypeMsgChains(ctx, database.GetSubtaskTypeMsgChainsParams{
		SubtaskID: sql.NullInt64{Int64: subtaskID, Valid: true},
		Type:      database.MsgchainTypeVerifier,
	})
	if err != nil {
		return 0, nil, err
	}
	// The chains come newest first.
	for _, chain := range chains {
		if verdict := storedVerdict(chain.Chain); verdict != nil {
			if verdict.Accepted.Bool() {
				verdict = nil
			}
			return len(chains), verdict, nil
		}
	}
	return len(chains), nil, nil
}

func storedVerdict(blob json.RawMessage) *tools.VerificationResult {
	var messages []llms.MessageContent
	if err := json.Unmarshal(blob, &messages); err != nil {
		return nil
	}
	for _, message := range slices.Backward(messages) {
		for _, part := range slices.Backward(message.Parts) {
			call, ok := part.(llms.ToolCall)
			if !ok || call.FunctionCall == nil || call.FunctionCall.Name != tools.VerificationResultToolName {
				continue
			}
			var verdict tools.VerificationResult
			if json.Unmarshal([]byte(call.FunctionCall.Arguments), &verdict) == nil && verdict.Validate() == nil {
				return &verdict
			}
		}
	}
	return nil
}

func (fp *flowProvider) timeIsSpent(ctx context.Context, taskID int64, settings runsettings.Settings) bool {
	if settings.TimeBudgetSeconds <= 0 {
		return false
	}
	task, err := fp.db.GetTask(ctx, taskID)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to read the time a task has used")
		return false
	}
	return runsettings.BudgetLevel(task.WorkSeconds, settings.TimeBudgetSeconds) >= runsettings.BudgetSpent
}

// reportCheck tells the user in the message log of the flow. It does not fail: the outcome of a
// check holds whether or not it could be shown.
func (fp *flowProvider) reportCheck(ctx context.Context, taskID, subtaskID int64, message string) {
	if _, err := fp.putMsgLog(ctx, database.MsglogTypeAdvice, &taskID, &subtaskID, 0, "", message); err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to report the check of a result")
	}
}

func (fp *flowProvider) performVerifier(
	ctx context.Context,
	taskID, subtaskID int64,
	claim string,
	previous []string,
) (*tools.VerificationResult, error) {
	const msgChainType = database.MsgchainTypeVerifier
	optAgentType := agentByChain[msgChainType]

	task, subtask, err := fp.getTaskAndSubtask(ctx, &taskID, &subtaskID)
	if err != nil {
		return nil, err
	}
	findings, err := fp.findingsOfSubtask(ctx, subtaskID)
	if err != nil {
		return nil, err
	}

	initiator := database.MsgchainTypePrimaryAgent
	if agentCtx, ok := tools.GetAgentContext(ctx); ok {
		initiator = agentCtx.CurrentAgentType
	}
	ctx = tools.PutAgentContext(ctx, msgChainType)

	var verdict *tools.VerificationResult
	executor, err := fp.executor.GetVerifierExecutor(tools.VerifierExecutorConfig{
		TaskID:    taskID,
		SubtaskID: subtaskID,
		Result: func(_ context.Context, _ string, args json.RawMessage) (string, error) {
			var result tools.VerificationResult
			if err := json.Unmarshal(args, &result); err != nil {
				return "", fmt.Errorf("failed to unmarshal verification result: %w", err)
			}
			if err := result.Validate(); err != nil {
				return "", fmt.Errorf("invalid verification result: %w", err)
			}
			verdict = &result
			return "verdict received", nil
		},
		Summarizer: fp.GetSummarizeResultHandler(&taskID, &subtaskID),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get verifier executor: %w", err)
	}

	userContext := map[string]any{
		"Task":             boundedTask(*task),
		"Subtask":          boundedSubtask(*subtask),
		"Result":           shorten(claim, verifierTextLimit),
		"Findings":         findings,
		"PreviousProblems": previous,
	}
	systemContext := map[string]any{
		"VerificationResultToolName": tools.VerificationResultToolName,
		"ReviewFindingToolName":      tools.ReviewFindingToolName,
		"RecheckFindingToolName":     tools.RecheckFindingToolName,
		"SearchToolCallsToolName":    tools.SearchToolCallsToolName,
		"ReadToolCallToolName":       tools.ReadToolCallToolName,
		"SearchAttackChainToolName":  tools.SearchAttackChainToolName,
		"TerminalToolName":           tools.TerminalToolName,
		"FileToolName":               tools.FileToolName,
		"BrowserToolName":            tools.BrowserToolName,
		"BrowserEnabled":             executor.IsFunctionExists(tools.BrowserToolName),
		"SummarizationToolName":      cast.SummarizationToolName,
		"SummarizedContentPrefix":    strings.ReplaceAll(csum.SummarizedContentPrefix, "\n", "\\n"),
		"DockerImage":                fp.image,
		"Cwd":                        docker.WorkFolderPathInContainer,
		"ContainerPorts":             fp.getContainerPortsDescription(),
		"Lang":                       fp.language,
		"CurrentTime":                getCurrentTime(),
		"ToolPlaceholder":            ToolPlaceholder,
		"UserFiles":                  fp.userFilesListing(),
	}

	ctx, observation := obs.Observer.NewObservation(ctx)
	agent := observation.Agent(
		langfuse.WithAgentName(string(msgChainType)),
		langfuse.WithAgentInput(claim),
		langfuse.WithAgentMetadata(langfuse.Metadata{
			"user_context":   userContext,
			"system_context": systemContext,
		}),
	)
	ctx, _ = agent.Observation(ctx)

	user, err := fp.prompter.RenderTemplate(templates.PromptTypeQuestionVerifier, userContext)
	if err != nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to get user verifier template", err)
	}
	system, err := fp.prompter.RenderTemplate(templates.PromptTypeVerifier, systemContext)
	if err != nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to get system verifier template", err)
	}

	chain := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, system),
		llms.TextParts(llms.ChatMessageTypeHuman, user),
	}
	blob, err := json.Marshal(chain)
	if err != nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to marshal msg chain", err)
	}
	msgChain, err := fp.db.CreateMsgChain(ctx, database.CreateMsgChainParams{
		Type:          msgChainType,
		Model:         fp.Model(optAgentType),
		ModelProvider: string(fp.Type()),
		Chain:         blob,
		FlowID:        fp.flowID,
		TaskID:        database.Int64ToNullInt64(&taskID),
		SubtaskID:     database.Int64ToNullInt64(&subtaskID),
	})
	if err != nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to create msg chain", err)
	}

	runCtx := context.WithValue(ctx, profileRunKey{}, profileRun{chainID: msgChain.ID, maxCalls: verifierCallLimit})
	err = fp.performAgentChain(
		runCtx, optAgentType, msgChain.ID, &taskID, &subtaskID, chain, executor, fp.chainSummarizer(ctx),
	)
	if err != nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to perform verifier chain", err)
	}
	if verdict == nil {
		return nil, wrapErrorEndAgentSpan(ctx, agent, "failed to get a verdict", errors.New("the verifier gave none"))
	}
	agent.End(langfuse.WithAgentOutput(verdict))

	outcome := "Accepted. " + verdict.Summary
	if !verdict.Accepted.Bool() {
		outcome = "Not accepted. " + verdict.Summary + "\n\n" + problemList(verdict.Problems)
	}
	if _, err := fp.putAgentLog(ctx, initiator, msgChainType, claim, outcome, &taskID, &subtaskID); err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("failed to log the run of the verifier")
	}

	return verdict, nil
}

func (fp *flowProvider) findingsOfSubtask(ctx context.Context, subtaskID int64) ([]database.Finding, error) {
	all, err := fp.db.GetFlowFindings(ctx, fp.flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the findings of the flow: %w", err)
	}
	var findings []database.Finding
	for _, finding := range all {
		if finding.SubtaskID != (sql.NullInt64{Int64: subtaskID, Valid: true}) || len(findings) == verifierFindings {
			continue
		}
		finding.Title = shorten(finding.Title, verifierFindingLimit)
		finding.Target = shorten(finding.Target, verifierFindingLimit)
		finding.Description = shorten(finding.Description, verifierFindingLimit)
		finding.ProofOfConcept = shorten(finding.ProofOfConcept, verifierFindingLimit)
		findings = append(findings, finding)
	}
	return findings, nil
}

func boundedTask(task database.Task) database.Task {
	task.Input = shorten(task.Input, verifierTextLimit)
	task.Result = ""
	return task
}

func boundedSubtask(subtask database.Subtask) *database.Subtask {
	subtask.Description = shorten(subtask.Description, verifierTextLimit)
	subtask.Context = ""
	return &subtask
}

// shorten cuts text to limit bytes at the start of a character and says that it did.
func shorten(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + textTruncateMessage
}

func problemList(problems []string) string {
	var list strings.Builder
	for i, problem := range problems {
		if i == verifierProblems {
			fmt.Fprintf(&list, "- and %d more\n", len(problems)-i)
			break
		}
		fmt.Fprintf(&list, "- %s\n", shorten(problem, verifierProblemLimit))
	}
	return strings.TrimRight(list.String(), "\n")
}

func sentBackAnswer(verdict *tools.VerificationResult) string {
	return "The result check did not accept this result, so the subtask is not finished.\n\n" + verdict.Summary +
		"\n\n" + problemList(verdict.Problems) + "\n\nDo what is missing, or correct the result so that it claims " +
		"no more than the record shows, then call `" + tools.FinalyToolName + "` again. If the objective cannot " +
		"be reached, call it with success false."
}

func unconfirmedNote(lead string, verdict *tools.VerificationResult) string {
	return "\n\n---\n\n**Note: the result check did not confirm this result.** " + lead + ": " + verdict.Summary +
		"\n\n" + problemList(verdict.Problems)
}
