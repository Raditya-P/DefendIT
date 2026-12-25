package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/recheck"

	"github.com/sirupsen/logrus"
)

type RecheckFindingAction struct {
	FindingID Int64  `json:"finding_id" jsonschema:"required,type=integer" jsonschema_description:"Number of the finding"`
	Check     string `json:"check" jsonschema:"required,type=string,enum=open_redirect,enum=script_injection,enum=path_traversal,enum=sql_error" jsonschema_description:"The kind of weakness the finding describes. script_injection is script that a page reflects, sql_error an SQL injection that brings up an error of the database."`
	URL       String `json:"url" jsonschema:"required,type=string" jsonschema_description:"The full address of the affected page, with the other parameters it needs and without a payload. It must be on the target of the finding."`
	Parameter String `json:"parameter" jsonschema:"required,type=string" jsonschema_description:"Name of the one query parameter that is affected"`
	Message   string `json:"message" jsonschema:"required,title=Finding recheck message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary on what you have rechecked. Written in the engagement language declared by your system prompt."`
}

// commandRunner is the part of the terminal tool that runs a command in the sandbox.
type commandRunner interface {
	ExecCommand(ctx context.Context, cwd, command string, detach bool, timeout time.Duration) (string, error)
}

// findingRecheck reproduces a finding with requests and rules that no model has a say in. It sends
// them from the sandbox: from the server they would reach what only the server may.
type findingRecheck struct {
	flowID    int64
	taskID    *int64
	subtaskID *int64
	db        database.Querier
	fp        FindingProvider
	sandbox   commandRunner
}

// NewFindingRecheckTool takes the terminal tool of the flow, which logs each request and its answer.
func NewFindingRecheckTool(
	flowID int64, taskID, subtaskID *int64, db database.Querier, fp FindingProvider, terminal Tool,
) Tool {
	tool := &findingRecheck{flowID: flowID, taskID: taskID, subtaskID: subtaskID, db: db, fp: fp}
	if runner, ok := terminal.(commandRunner); ok && terminal.IsAvailable() {
		tool.sandbox = runner
	}
	return tool
}

func (f *findingRecheck) IsAvailable() bool {
	return f.db != nil && f.fp != nil && f.sandbox != nil && f.subtaskID != nil
}

func (f *findingRecheck) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if !f.IsAvailable() {
		return "", errors.New("findings cannot be rechecked")
	}

	var action RecheckFindingAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("nothing was rechecked, the arguments are malformed: %v: fix them and call the tool again", err), nil
	}
	id := action.FindingID.Int64()
	logger := logrus.WithContext(ctx).WithFields(enrichLogrusFields(f.flowID, f.taskID, f.subtaskID,
		logrus.Fields{"tool": name, "finding_id": id}))

	finding, err := f.db.GetFlowFinding(ctx, database.GetFlowFindingParams{ID: id, FlowID: f.flowID})
	switch {
	case errors.Is(err, sql.ErrNoRows) || (err == nil && finding.SubtaskID != sql.NullInt64{Int64: *f.subtaskID, Valid: true}):
		return fmt.Sprintf("nothing was rechecked: finding #%d is not one this subtask recorded", id), nil
	case err != nil:
		logger.WithError(err).Error("failed to get a finding to recheck")
		return "", fmt.Errorf("failed to get the finding: %w", err)
	case finding.Edited || finding.Status != database.FindingStatusOpen:
		return "nothing was rechecked: " + leftAsItIs(finding), nil
	}

	plan, err := recheck.NewPlan(recheck.Check(action.Check), finding.Target,
		action.URL.String(), strings.TrimSpace(action.Parameter.String()), recheck.NewToken())
	if err != nil {
		return fmt.Sprintf("nothing was rechecked: %v", err), nil
	}

	probe, err := f.reproduce(ctx, logger, plan)
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("the recheck was interrupted: %w", ctx.Err())
	case err != nil:
		return fmt.Sprintf("finding #%d could not be checked: %v. This says nothing about the finding; judge it by the record.", id, err), nil
	case probe == "":
		return fmt.Sprintf("finding #%d was not reproduced and is left as it is. That does not settle it: the check sends no "+
			"cookies, headers or forms and knows only one sign of the weakness. It is no evidence of a false positive; "+
			"judge the finding by the record.", id), nil
	}

	note := fmt.Sprintf("**Result check: confirmed.** Reproduced without AI, by a fixed rule for %s: %s. "+
		"Request: `GET %s`. The same request with a harmless value did not show it: `GET %s`.",
		strings.ReplaceAll(action.Check, "_", " "), plan.Proof(), probe, plan.Baseline)
	stored, changed, err := f.fp.ReviewFinding(ctx, id, *f.subtaskID, database.FindingStatusConfirmed, note)
	switch {
	case errors.Is(err, ErrNotOfSubtask):
		return fmt.Sprintf("the finding was reproduced, but finding #%d is no longer one of this subtask", id), nil
	case err != nil:
		logger.WithError(err).Error("failed to confirm a reproduced finding")
		return "", fmt.Errorf("failed to confirm the finding: %w", err)
	case !changed:
		return "the finding was reproduced, but " + leftAsItIs(stored), nil
	}
	return fmt.Sprintf("finding #%d was reproduced and is now %s; it needs no verdict of yours", stored.ID, stored.Status), nil
}

// reproduce returns the probe that brought the weakness up, or "" if none did. An error means that
// at least one request gave no usable answer, so that the rest cannot rule the weakness out.
func (f *findingRecheck) reproduce(ctx context.Context, logger *logrus.Entry, plan recheck.Plan) (string, error) {
	baseline, err := f.send(ctx, logger, plan.Baseline)
	if err != nil {
		return "", err
	}
	var doubt error
	for _, probe := range plan.Probes {
		response, err := f.send(ctx, logger, probe)
		if err != nil {
			doubt = err
			continue
		}
		reproduced, err := plan.Judge(probe, baseline, response)
		if reproduced {
			return probe, nil
		}
		if err != nil {
			doubt = err
		}
	}
	return "", doubt
}

func (f *findingRecheck) send(ctx context.Context, logger *logrus.Entry, address string) (recheck.Response, error) {
	boundary := recheck.NewToken()
	output, err := f.sandbox.ExecCommand(ctx, "", recheck.Command(address, boundary), false, recheck.CommandTimeout)
	if err != nil {
		// The error may quote the page, which the verifier must not take for words of this tool.
		logger.WithError(err).Warn("failed to send a request of a recheck")
		return recheck.Response{}, errors.New("the sandbox did not run the request")
	}
	return recheck.ParseResponse(output, boundary)
}

func leftAsItIs(finding database.Finding) string {
	return fmt.Sprintf("finding #%d is left as it is: it already has the status %s or a person has edited it",
		finding.ID, finding.Status)
}
