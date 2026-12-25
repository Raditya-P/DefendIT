package controller

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/providers"
	"defendit/pkg/providers/provider"
	"defendit/pkg/report"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
	"github.com/sqlc-dev/pqtype"
)

const (
	reportGenerationTimeout = 30 * time.Minute
	reportStoreTimeout      = 30 * time.Second
	maxReportErrorLength    = 2000
	evidencePageSize        = 200
	interruptedReportError  = "The server restarted while the report was being generated."
)

// ErrReportBusy is returned while a report of the flow is still being generated.
var ErrReportBusy = errors.New("a report of this flow is already being generated")

type ReportRequest struct {
	Template report.Template
	// Layout and TemplateName are of the template of the user, for TemplateCustom only.
	Layout       *report.Layout
	TemplateName string
	Title        string
	Client       string
	// Language of the narrative; empty means the language of the flow.
	Language string
	// ExtractFindings has a model read findings out of the finished work first. It never touches
	// what the user edited.
	ExtractFindings bool
}

// ReportController makes reports in the background. Every method returns as soon as the report is
// marked as being generated; the result arrives through the subscriptions of the flow.
type ReportController interface {
	CreateReport(ctx context.Context, flow database.Flow, request ReportRequest) (database.FlowReport, error)
	// ReviseReport applies a plain-language instruction to the narrative.
	ReviseReport(ctx context.Context, flow database.Flow, reportID int64, instruction string) (database.FlowReport, error)
	// RefreshReport rebuilds the document from the current findings and keeps the narrative.
	// It asks no model.
	RefreshReport(ctx context.Context, flow database.Flow, reportID int64) (database.FlowReport, error)
	// FailInterrupted settles the reports a previous process left unfinished. Call it before the
	// first report is made.
	FailInterrupted(ctx context.Context) error
}

type reportController struct {
	db    database.Querier
	provs providers.ProviderController
	subs  subscriptions.SubscriptionsController
}

func NewReportController(
	db database.Querier,
	provs providers.ProviderController,
	subs subscriptions.SubscriptionsController,
) ReportController {
	return &reportController{db: db, provs: provs, subs: subs}
}

func (rc *reportController) FailInterrupted(ctx context.Context) error {
	return rc.db.FailInterruptedFlowReports(ctx, interruptedReportError)
}

func (rc *reportController) CreateReport(
	ctx context.Context,
	flow database.Flow,
	request ReportRequest,
) (database.FlowReport, error) {
	layout, ok := report.Shipped(request.Template)
	if request.Template == report.TemplateCustom && request.Layout != nil {
		layout, ok = *request.Layout, true
	}
	if !ok {
		return database.FlowReport{}, fmt.Errorf("unknown report template %q", request.Template)
	}
	encoded, err := json.Marshal(layout)
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to store the layout of the report: %w", err)
	}

	reports, err := rc.db.GetFlowReports(ctx, flow.ID)
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to get flow reports: %w", err)
	}
	if slices.ContainsFunc(reports, func(r database.FlowReport) bool { return r.Status == database.ReportStatusGenerating }) {
		return database.FlowReport{}, ErrReportBusy
	}

	title := report.OneLine(request.Title)
	if title == "" {
		title = "Security Assessment: " + flow.Title
	}
	language := report.OneLine(request.Language)
	if language == "" {
		language = flow.Language
	}

	stored, err := rc.db.CreateFlowReport(ctx, database.CreateFlowReportParams{
		Template:     database.ReportKind(request.Template),
		Title:        title,
		Client:       report.OneLine(request.Client),
		Language:     language,
		FlowID:       flow.ID,
		Layout:       pqtype.NullRawMessage{RawMessage: encoded, Valid: true},
		TemplateName: request.TemplateName,
	})
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to create a report: %w", err)
	}

	rc.publisher(flow).FlowReportAdded(ctx, stored)
	rc.start(ctx, flow, stored, func(ctx context.Context, in *report.Input) error {
		return rc.compose(ctx, flow, in, request.ExtractFindings)
	})

	return stored, nil
}

func (rc *reportController) ReviseReport(
	ctx context.Context,
	flow database.Flow,
	reportID int64,
	instruction string,
) (database.FlowReport, error) {
	if strings.TrimSpace(instruction) == "" {
		return database.FlowReport{}, errors.New("instruction is required")
	}

	return rc.rework(ctx, flow, reportID, func(ctx context.Context, in *report.Input) error {
		complete, err := rc.completer(ctx, flow)
		if err != nil {
			return err
		}
		narrative, err := report.Revise(ctx, complete, *in, instruction)
		if errors.Is(err, report.ErrNoChange) {
			return fmt.Errorf("%w; to correct a finding, edit it and refresh the report", err)
		}
		if err != nil {
			return fmt.Errorf("the report was not revised: %w", err)
		}
		in.Narrative = narrative
		return nil
	})
}

func (rc *reportController) RefreshReport(
	ctx context.Context,
	flow database.Flow,
	reportID int64,
) (database.FlowReport, error) {
	return rc.rework(ctx, flow, reportID, func(context.Context, *report.Input) error { return nil })
}

// narrator fills in what a report needs from a model. The document is built whatever it returns;
// the error is shown beside it.
type narrator func(ctx context.Context, in *report.Input) error

func (rc *reportController) rework(
	ctx context.Context,
	flow database.Flow,
	reportID int64,
	narrate narrator,
) (database.FlowReport, error) {
	if _, err := rc.db.GetFlowReport(ctx, database.GetFlowReportParams{ID: reportID, FlowID: flow.ID}); err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to get the report: %w", err)
	}

	stored, err := rc.db.ClaimFlowReport(ctx, database.ClaimFlowReportParams{ID: reportID, FlowID: flow.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return database.FlowReport{}, ErrReportBusy
	}
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to start the report: %w", err)
	}

	rc.publisher(flow).FlowReportUpdated(ctx, stored)
	rc.start(ctx, flow, stored, narrate)

	return stored, nil
}

func (rc *reportController) start(ctx context.Context, flow database.Flow, stored database.FlowReport, narrate narrator) {
	detached := context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(detached, reportGenerationTimeout)
		defer cancel()

		finished, err := rc.build(ctx, flow, stored, narrate)
		if err != nil {
			ctx, cancel := context.WithTimeout(detached, reportStoreTimeout)
			defer cancel()
			finished, err = rc.db.FailFlowReport(ctx, database.FailFlowReportParams{Error: reportError(err), ID: stored.ID})
		}
		if errors.Is(err, sql.ErrNoRows) {
			return // deleted while it was being generated
		}
		if err != nil {
			logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{
				"flow_id": flow.ID, "report_id": stored.ID,
			}).Error("failed to store the outcome of a report")
			return
		}
		rc.publisher(flow).FlowReportUpdated(detached, finished)
	}()
}

func (rc *reportController) build(
	ctx context.Context,
	flow database.Flow,
	stored database.FlowReport,
	narrate narrator,
) (database.FlowReport, error) {
	layout, err := report.StoredLayout(report.Template(stored.Template), stored.Layout.RawMessage)
	if err != nil {
		return database.FlowReport{}, err
	}
	in := report.Input{
		Layout:    layout,
		Flow:      flow.Title,
		Title:     stored.Title,
		Client:    stored.Client,
		Language:  stored.Language,
		CreatedAt: time.Now().UTC(),
	}
	if err := json.Unmarshal(stored.Narrative, &in.Narrative); err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to read the stored narrative: %w", err)
	}

	if in.Work, err = rc.work(ctx, flow.ID); err != nil {
		return database.FlowReport{}, err
	}
	if in.Findings, err = rc.findings(ctx, flow.ID); err != nil {
		return database.FlowReport{}, err
	}
	if in.Branding, err = LoadReportBranding(ctx, rc.db, flow.UserID); err != nil {
		return database.FlowReport{}, err
	}

	note := narrate(ctx, &in)
	if ctx.Err() != nil {
		return database.FlowReport{}, fmt.Errorf("the report took longer than %s: %w", reportGenerationTimeout, note)
	}

	// Measured only now, because extracting findings adds to the chain.
	if layout.Uses(report.BlockCoverage) {
		if in.Coverage, err = rc.coverage(ctx, flow.ID); err != nil {
			note = errors.Join(note, fmt.Errorf("what was not tested could not be worked out: %w", err))
		}
	}

	narrative, err := json.Marshal(in.Narrative)
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to store the narrative: %w", err)
	}
	unseen, err := rc.diagnose(ctx, flow.ID, in)
	if err != nil {
		note = errors.Join(note, fmt.Errorf("the values in the report could not be checked against the flow: %w", err))
	}
	diagnostics, err := json.Marshal(unseen)
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to store the diagnostics: %w", err)
	}

	finished, err := rc.db.FinishFlowReport(ctx, database.FinishFlowReportParams{
		Narrative:   narrative,
		Content:     database.SanitizeUTF8(report.Markdown(in)),
		Diagnostics: diagnostics,
		Error:       reportError(note),
		ID:          stored.ID,
	})
	if err != nil {
		return database.FlowReport{}, fmt.Errorf("failed to store the report: %w", err)
	}
	return finished, nil
}

func (rc *reportController) compose(ctx context.Context, flow database.Flow, in *report.Input, extract bool) error {
	complete, err := rc.completer(ctx, flow)
	if err != nil {
		return err
	}

	var notes []error
	if extract {
		if err := rc.extract(ctx, flow, complete, in); err != nil {
			notes = append(notes, fmt.Errorf("findings were not extracted from the work: %w", err))
		}
	}

	narrative, err := report.Compose(ctx, complete, *in)
	if err != nil {
		notes = append(notes, fmt.Errorf("the narrative is incomplete: %w", err))
	}
	in.Narrative = narrative
	return errors.Join(notes...)
}

func (rc *reportController) extract(
	ctx context.Context,
	flow database.Flow,
	complete report.Completer,
	in *report.Input,
) error {
	extracted, err := report.Extract(ctx, complete, *in)
	if err != nil {
		return err
	}

	recorder := NewFindingRecorder(rc.db, flow.ID, rc.publisher(flow))
	for _, finding := range extracted {
		if _, err := recorder.RecordFinding(ctx, finding, database.FindingSourceExtracted, nil, nil); err != nil {
			return err
		}
	}

	in.Findings, err = rc.findings(ctx, flow.ID)
	return err
}

func (rc *reportController) completer(ctx context.Context, flow database.Flow) (report.Completer, error) {
	prv, err := rc.provs.GetProvider(ctx, provider.ProviderName(flow.ModelProviderName), flow.UserID)
	if err != nil {
		return nil, fmt.Errorf("the model provider %q of the flow is not available: %w", flow.ModelProviderName, err)
	}
	return providers.ReportCompleter(rc.db, prv, flow.ID), nil
}

func (rc *reportController) publisher(flow database.Flow) subscriptions.FlowPublisher {
	return rc.subs.NewFlowPublisher(flow.UserID, flow.ID)
}

// findings leaves out the false positives.
func (rc *reportController) findings(ctx context.Context, flowID int64) ([]report.Finding, error) {
	stored, err := rc.db.GetFlowFindings(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get flow findings: %w", err)
	}

	findings := make([]report.Finding, 0, len(stored))
	for _, finding := range stored {
		if finding.Status != database.FindingStatusFalsePositive {
			findings = append(findings, ReportFinding(finding))
		}
	}
	return findings, nil
}

func (rc *reportController) work(ctx context.Context, flowID int64) ([]report.Work, error) {
	tasks, err := rc.db.GetFlowTasks(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get flow tasks: %w", err)
	}
	subtasks, err := rc.db.GetFlowSubtasks(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get flow subtasks: %w", err)
	}

	var work []report.Work
	for _, task := range tasks {
		work = append(work, report.Work{
			Title: task.Title, Status: string(task.Status), Input: task.Input, Result: task.Result,
		})
		for _, subtask := range subtasks {
			if subtask.TaskID == task.ID {
				work = append(work, report.Work{
					Title: subtask.Title, Status: string(subtask.Status), Input: subtask.Description, Result: subtask.Result, Subtask: true,
				})
			}
		}
	}

	assistants, err := rc.db.GetFlowAssistants(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("failed to get flow assistants: %w", err)
	}
	for _, assistant := range slices.Backward(assistants) {
		logs, err := rc.db.GetFlowAssistantLogs(ctx, database.GetFlowAssistantLogsParams{FlowID: flowID, AssistantID: assistant.ID})
		if err != nil {
			return nil, fmt.Errorf("failed to get assistant logs: %w", err)
		}
		work = append(work, assistantWork(assistant, logs))
	}
	return work, nil
}

// assistantWork is one assistant chat as one piece of work: what was asked, and what it answered.
func assistantWork(assistant database.Assistant, logs []database.Assistantlog) report.Work {
	var asked, answered []string
	for _, entry := range logs {
		switch entry.Type {
		case database.MsglogTypeInput:
			asked = append(asked, entry.Message)
		case database.MsglogTypeAnswer, database.MsglogTypeReport, database.MsglogTypeDone:
			answered = append(answered, entry.Message)
			if entry.Result != "" {
				answered = append(answered, entry.Result)
			}
		}
	}
	return report.Work{
		Title:  assistant.Title,
		Status: string(assistant.Status),
		Input:  strings.Join(asked, "\n\n"),
		Result: strings.Join(answered, "\n\n"),
	}
}

// coverage measures the attack chain of the flow against its findings, attempts and commands.
func (rc *reportController) coverage(ctx context.Context, flowID int64) (*attack.Coverage, error) {
	graph, err := rc.chain(ctx, flowID)
	if err != nil {
		return nil, err
	}
	tested, err := rc.tested(ctx, flowID)
	if err != nil {
		return nil, err
	}
	coverage := attack.Cover(graph, tested)
	return &coverage, nil
}

func (rc *reportController) chain(ctx context.Context, flowID int64) (attack.Graph, error) {
	var graph attack.Graph
	nodes, err := rc.db.GetFlowAttackNodes(ctx, flowID)
	if err != nil {
		return graph, fmt.Errorf("failed to get attack nodes: %w", err)
	}
	edges, err := rc.db.GetFlowAttackEdges(ctx, flowID)
	if err != nil {
		return graph, fmt.Errorf("failed to get attack edges: %w", err)
	}

	ids := make(map[int64]attack.NodeID, len(nodes))
	for _, stored := range nodes {
		node := attack.Node{NodeID: attack.NodeID{Kind: attack.Kind(stored.Kind), Key: stored.Key}, Label: stored.Label}
		if err := json.Unmarshal(stored.Properties, &node.Properties); err != nil {
			return graph, fmt.Errorf("failed to read the properties of attack node %d: %w", stored.ID, err)
		}
		if stored.FindingID.Valid {
			node.FindingID = &stored.FindingID.Int64
		}
		ids[stored.ID] = node.NodeID
		graph.Nodes = append(graph.Nodes, node)
	}
	for _, edge := range edges {
		graph.Edges = append(graph.Edges, attack.Edge{
			From: ids[edge.FromID], To: ids[edge.ToID], Relation: attack.Relation(edge.Kind),
		})
	}
	return graph, nil
}

// tested returns the addresses the terminal commands of the flow tested. An output that a model
// shortened does not prove how the command ended.
func (rc *reportController) tested(ctx context.Context, flowID int64) ([]string, error) {
	var targets []string
	page := database.SearchFlowToolcallsParams{
		FlowID: flowID, Tool: tools.TerminalToolName, MaxRows: evidencePageSize,
		Word1: "%", Word2: "%", Word3: "%", Word4: "%", Word5: "%",
	}
	for {
		calls, err := rc.db.SearchFlowToolcalls(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("failed to get the commands of the flow: %w", err)
		}
		for _, call := range calls {
			var command tools.TerminalAction
			if call.Status != database.ToolcallStatusFinished || call.Summarized || json.Unmarshal(call.Args, &command) != nil {
				continue
			}
			targets = append(targets, attack.CommandTargets(command.Input, call.Result)...)
		}
		if len(calls) < evidencePageSize {
			return targets, nil
		}
		page.BeforeID = calls[len(calls)-1].ID
	}
}

// diagnose lists the addresses, names and versions of the document that nothing in the flow backs up.
func (rc *reportController) diagnose(ctx context.Context, flowID int64, in report.Input) ([]report.Identifier, error) {
	evidence := report.NewEvidence(in.Identifiers())

	// The terminal and the search engines keep their raw output in logs of their own; the results
	// of the other tools are written by a model and prove nothing.
	page := database.GetFlowEvidenceParams{FlowID: flowID, PageSize: evidencePageSize}
	for name, toolType := range tools.GetToolTypeMapping() {
		if toolType == tools.SearchNetworkToolType {
			page.Tools = append(page.Tools, name)
		}
	}
	for !evidence.Complete() {
		rows, err := rc.db.GetFlowEvidence(ctx, page)
		if err != nil {
			return []report.Identifier{}, err
		}
		for _, row := range rows {
			evidence.Add(row.Body)
		}
		if len(rows) < evidencePageSize {
			break
		}
		page.AfterSource, page.AfterID = rows[len(rows)-1].Source, rows[len(rows)-1].ID
	}
	return evidence.Unseen(), nil
}

func reportError(err error) string {
	if err == nil {
		return ""
	}
	text := []rune(database.SanitizeUTF8(err.Error()))
	return string(text[:min(len(text), maxReportErrorLength)])
}

// LoadReportBranding returns the empty branding for a user that has saved none.
func LoadReportBranding(ctx context.Context, db database.Querier, userID int64) (report.Branding, error) {
	stored, err := db.GetReportBranding(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return report.Branding{}, nil
	}
	if err != nil {
		return report.Branding{}, fmt.Errorf("failed to get the report branding: %w", err)
	}
	return report.Branding{Company: stored.Company, Accent: stored.Accent, Footer: stored.Footer, Logo: stored.Logo}, nil
}
