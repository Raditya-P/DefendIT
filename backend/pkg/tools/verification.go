package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"defendit/pkg/database"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/langchaingo/llms"
)

// maxReviewReason bounds what a verdict adds to the text of a finding, in runes.
const maxReviewReason = 1000

// Unfinished is the typed answer of a barrier that did not take the call. The handler returns it as
// its error; Execute records Answer as the result of the call and returns both, and the agent works on.
type Unfinished struct {
	Answer string
}

func (u *Unfinished) Error() string { return "the barrier did not take the call" }

// ErrNotOfSubtask is returned for a finding that the subtask under check did not record.
var ErrNotOfSubtask = errors.New("this subtask did not record the finding")

type VerificationResult struct {
	Accepted *Bool   `json:"accepted" jsonschema:"required,type=boolean" jsonschema_description:"True if the result answers the subtask and the record supports what it claims"`
	Summary  string  `json:"summary" jsonschema:"required" jsonschema_description:"One or two sentences on what you checked and what you concluded, in the engagement language."`
	Problems Strings `json:"problems" jsonschema_description:"Required when accepted is false: each thing that is wrong or missing, with what the record says instead. Empty when accepted."`
	Message  string  `json:"message" jsonschema:"required,title=Verification message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence recap of the verdict. Written in the engagement language declared by your system prompt."`
}

// Validate also drops blank problems, so that a refusal has at least one that says something.
func (v *VerificationResult) Validate() error {
	kept := make(Strings, 0, len(v.Problems))
	for _, problem := range v.Problems {
		if problem = strings.TrimSpace(problem); problem != "" {
			kept = append(kept, problem)
		}
	}
	v.Problems = kept

	switch {
	case v.Accepted == nil:
		return errors.New("accepted is required")
	case strings.TrimSpace(v.Summary) == "":
		return errors.New("summary is required")
	case !v.Accepted.Bool() && len(v.Problems) == 0:
		return errors.New("problems must say what is wrong or missing when the result is not accepted")
	}
	return nil
}

const (
	verdictConfirmed     = "confirmed"
	verdictFalsePositive = "false_positive"
	verdictUnsure        = "unsure"
)

type ReviewFindingAction struct {
	FindingID Int64  `json:"finding_id" jsonschema:"required,type=integer" jsonschema_description:"Number of the finding"`
	Verdict   string `json:"verdict" jsonschema:"required,type=string,enum=confirmed,enum=false_positive,enum=unsure" jsonschema_description:"confirmed: the record proves it. false_positive: the record shows it is not true. unsure: the record does not settle it."`
	Reason    string `json:"reason" jsonschema:"required" jsonschema_description:"What in the record led to the verdict, in the engagement language."`
	Message   string `json:"message" jsonschema:"required,title=Finding review message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary on the verdict. Written in the engagement language declared by your system prompt."`
}

type findingReview struct {
	flowID    int64
	taskID    *int64
	subtaskID *int64
	fp        FindingProvider
}

func NewFindingReviewTool(flowID int64, taskID, subtaskID *int64, fp FindingProvider) Tool {
	return &findingReview{flowID: flowID, taskID: taskID, subtaskID: subtaskID, fp: fp}
}

func (f *findingReview) IsAvailable() bool { return f.fp != nil && f.subtaskID != nil }

func (f *findingReview) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if !f.IsAvailable() {
		return "", errors.New("findings are not available")
	}

	var action ReviewFindingAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("the verdict was not stored, its arguments are malformed: %v: fix them and call the tool again", err), nil
	}

	var status database.FindingStatus
	switch action.Verdict {
	case verdictConfirmed:
		status = database.FindingStatusConfirmed
	case verdictFalsePositive:
		status = database.FindingStatusFalsePositive
	case verdictUnsure:
		return fmt.Sprintf("finding #%d is left as it is", action.FindingID.Int64()), nil
	default:
		return fmt.Sprintf("the verdict was not stored, %q is none of %s, %s and %s",
			action.Verdict, verdictConfirmed, verdictFalsePositive, verdictUnsure), nil
	}
	reason := strings.TrimSpace(action.Reason)
	if reason == "" {
		return "the verdict was not stored, fill in reason and call the tool again", nil
	}
	if utf8.RuneCountInString(reason) > maxReviewReason {
		reason = string([]rune(reason)[:maxReviewReason]) + "…"
	}

	stored, changed, err := f.fp.ReviewFinding(ctx, action.FindingID.Int64(), *f.subtaskID, status,
		fmt.Sprintf("**Result check: %s.** %s", strings.ReplaceAll(action.Verdict, "_", " "), reason))
	switch {
	case errors.Is(err, ErrNotOfSubtask):
		return fmt.Sprintf("the verdict was not stored: finding #%d is not one this subtask recorded",
			action.FindingID.Int64()), nil
	case err != nil:
		logrus.WithContext(ctx).WithError(err).WithFields(enrichLogrusFields(f.flowID, f.taskID, f.subtaskID,
			logrus.Fields{"tool": name, "finding_id": action.FindingID.Int64()})).Error("failed to review a finding")
		return "", fmt.Errorf("failed to review the finding: %w", err)
	case !changed:
		return fmt.Sprintf("finding #%d is left as it is: it already has the status %s or a person has edited it",
			stored.ID, stored.Status), nil
	}
	return fmt.Sprintf("finding #%d is now %s", stored.ID, stored.Status), nil
}

// VerifierExecutorConfig describes the agent that checks the result of a subtask. It reads the
// record and can look for itself, and has nothing that delegates, asks the user or records.
type VerifierExecutorConfig struct {
	TaskID     int64
	SubtaskID  int64
	Result     ExecutorHandler
	Summarizer SummarizeHandler
}

func (fte *flowToolsExecutor) GetVerifierExecutor(cfg VerifierExecutorConfig) (ContextToolsExecutor, error) {
	if cfg.Result == nil {
		return nil, errors.New("verification result handler is required")
	}

	container, err := fte.db.GetFlowPrimaryContainer(context.Background(), fte.flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get container %d: %w", fte.flowID, err)
	}
	taskID, subtaskID := &cfg.TaskID, &cfg.SubtaskID
	terminal := NewTerminalTool(
		fte.flowID, taskID, subtaskID, container.ID, container.LocalID.String,
		fte.cfg.TenantPrefix(), fte.docker, fte.tlp,
		time.Duration(fte.cfg.TerminalToolTimeout)*time.Second,
	)

	ce := &customExecutor{
		userID:      fte.userID,
		flowID:      fte.flowID,
		taskID:      taskID,
		subtaskID:   subtaskID,
		mlp:         fte.mlp,
		tclp:        fte.tclp,
		replacer:    fte.replacer,
		vslp:        fte.vslp,
		db:          fte.db,
		store:       fte.store,
		guard:       fte.guard,
		definitions: []llms.FunctionDefinition{registryDefinitions[VerificationResultToolName]},
		handlers:    map[string]ExecutorHandler{VerificationResultToolName: cfg.Result},
		barriers:    map[string]struct{}{VerificationResultToolName: {}},
		summarizer:  cfg.Summarizer,
	}

	add := func(name string, tool Tool) {
		if tool.IsAvailable() {
			ce.definitions = append(ce.definitions, registryDefinitions[name])
			ce.handlers[name] = tool.Handle
		}
	}
	recall := NewRecallTool(fte.flowID, fte.db)
	add(SearchToolCallsToolName, recall)
	add(ReadToolCallToolName, recall)
	add(SearchAttackChainToolName, NewAttackTool(fte.flowID, taskID, subtaskID, fte.db, fte.ap))
	for _, name := range []string{TerminalToolName, FileToolName} {
		ce.definitions = append(ce.definitions, registryDefinitions[name])
		ce.handlers[name] = terminal.Handle
	}
	add(BrowserToolName, NewBrowserTool(fte.flowID, taskID, subtaskID, fte.cfg.DataDir,
		fte.cfg.ScraperPrivateURL, fte.cfg.ScraperPublicURL, fte.scp))
	add(ReviewFindingToolName, NewFindingReviewTool(fte.flowID, taskID, subtaskID, fte.fp))

	return ce, nil
}
