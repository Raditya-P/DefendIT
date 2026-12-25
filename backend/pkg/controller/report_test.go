package controller

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/providers"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"
	"defendit/pkg/report"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type reportDB struct {
	attackStore

	mx       sync.Mutex
	report   database.FlowReport
	findings []database.Finding
	chains   []database.CreateMsgChainParams
	asked    []database.GetFlowEvidenceParams
	evidence []string
	checkErr error
	deleted  bool
	commands []database.Toolcall
	searched []database.SearchFlowToolcallsParams
}

func (q *reportDB) GetFlowAttackNodes(ctx context.Context, _ int64) ([]database.AttackNode, error) {
	q.attackMx.Lock()
	defer q.attackMx.Unlock()
	return slices.Clone(q.nodes), errors.Join(q.chainErr, ctx.Err())
}

func (q *reportDB) GetFlowAttackEdges(ctx context.Context, _ int64) ([]database.AttackEdge, error) {
	q.attackMx.Lock()
	defer q.attackMx.Unlock()
	return slices.Clone(q.edges), ctx.Err()
}

// SearchFlowToolcalls pages through commands, which stand newest first.
func (q *reportDB) SearchFlowToolcalls(ctx context.Context, arg database.SearchFlowToolcallsParams) ([]database.Toolcall, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	q.searched = append(q.searched, arg)
	var page []database.Toolcall
	for _, call := range q.commands {
		if (arg.BeforeID == 0 || call.ID < arg.BeforeID) && int64(len(page)) < arg.MaxRows {
			page = append(page, call)
		}
	}
	return page, ctx.Err()
}

func (q *reportDB) GetFlowReports(context.Context, int64) ([]database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	if q.report.ID == 0 {
		return nil, nil
	}
	return []database.FlowReport{q.report}, nil
}

func (q *reportDB) GetFlowReport(_ context.Context, arg database.GetFlowReportParams) (database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	if q.report.ID != arg.ID {
		return database.FlowReport{}, sql.ErrNoRows
	}
	return q.report, nil
}

func (q *reportDB) CreateFlowReport(ctx context.Context, arg database.CreateFlowReportParams) (database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	q.report = database.FlowReport{
		ID: 7, Status: database.ReportStatusGenerating, Template: arg.Template, Title: arg.Title, Client: arg.Client,
		Language: arg.Language, FlowID: arg.FlowID, Layout: arg.Layout, TemplateName: arg.TemplateName, Narrative: json.RawMessage(`{}`), Diagnostics: json.RawMessage(`[]`),
	}
	return q.report, ctx.Err()
}

func (q *reportDB) ClaimFlowReport(ctx context.Context, _ database.ClaimFlowReportParams) (database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	if q.report.Status == database.ReportStatusGenerating {
		return database.FlowReport{}, sql.ErrNoRows
	}
	q.report.Status, q.report.Error = database.ReportStatusGenerating, ""
	return q.report, ctx.Err()
}

func (q *reportDB) FinishFlowReport(ctx context.Context, arg database.FinishFlowReportParams) (database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	if err := ctx.Err(); err != nil {
		return database.FlowReport{}, err
	}
	if q.deleted {
		return database.FlowReport{}, sql.ErrNoRows
	}
	q.report.Status = database.ReportStatusReady
	q.report.Narrative, q.report.Content, q.report.Diagnostics, q.report.Error = arg.Narrative, arg.Content, arg.Diagnostics, arg.Error
	return q.report, nil
}

func (q *reportDB) FailFlowReport(ctx context.Context, arg database.FailFlowReportParams) (database.FlowReport, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	if err := ctx.Err(); err != nil {
		return database.FlowReport{}, err
	}
	if q.deleted {
		return database.FlowReport{}, sql.ErrNoRows
	}
	q.report.Status, q.report.Error = database.ReportStatusFailed, arg.Error
	return q.report, nil
}

func (q *reportDB) GetFlowFindings(ctx context.Context, _ int64) ([]database.Finding, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	return slices.Clone(q.findings), ctx.Err()
}

func (q *reportDB) RecordFinding(ctx context.Context, arg database.RecordFindingParams) (database.Finding, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	finding := database.Finding{
		ID: int64(len(q.findings) + 1), Title: arg.Title, Severity: arg.Severity, Status: database.FindingStatusOpen,
		Source: arg.Source, Target: arg.Target, Description: arg.Description, CvssScore: arg.CvssScore, FlowID: arg.FlowID,
	}
	q.findings = append(q.findings, finding)
	return finding, ctx.Err()
}

func (q *reportDB) GetFlowTasks(ctx context.Context, _ int64) ([]database.Task, error) {
	return []database.Task{
		{ID: 1, Title: "Test the shop", Status: database.TaskStatusFinished, Input: "Test it", Result: "One hit"},
		{ID: 2, Title: "Write up", Status: database.TaskStatusWaiting},
	}, ctx.Err()
}

func (q *reportDB) GetFlowSubtasks(ctx context.Context, _ int64) ([]database.Subtask, error) {
	return []database.Subtask{
		{ID: 1, TaskID: 1, Title: "Scan ports", Status: database.SubtaskStatusFinished},
		{ID: 2, TaskID: 2, Title: "Collect evidence", Status: database.SubtaskStatusCreated},
	}, ctx.Err()
}

func (q *reportDB) GetFlowAssistants(ctx context.Context, _ int64) ([]database.Assistant, error) {
	return []database.Assistant{{ID: 9, Title: "Chat", Status: database.AssistantStatusWaiting}}, ctx.Err()
}

func (q *reportDB) GetFlowAssistantLogs(ctx context.Context, _ database.GetFlowAssistantLogsParams) ([]database.Assistantlog, error) {
	return []database.Assistantlog{
		{Type: database.MsglogTypeInput, Message: "Is TLS fine?"},
		{Type: database.MsglogTypeThoughts, Message: "private musing"},
		{Type: database.MsglogTypeAnswer, Message: "It offers TLS 1.0"},
	}, ctx.Err()
}

func (q *reportDB) GetReportBranding(context.Context, int64) (database.ReportBranding, error) {
	return database.ReportBranding{Company: "Acme Security"}, nil
}

func (q *reportDB) GetFlowEvidence(ctx context.Context, arg database.GetFlowEvidenceParams) ([]database.GetFlowEvidenceRow, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	q.asked = append(q.asked, arg)
	if q.checkErr != nil {
		return nil, q.checkErr
	}
	var page []database.GetFlowEvidenceRow
	for i := arg.AfterID; i < int64(len(q.evidence)) && int64(len(page)) < arg.PageSize; i++ {
		page = append(page, database.GetFlowEvidenceRow{Source: 3, ID: i + 1, Body: q.evidence[i]})
	}
	return page, ctx.Err()
}

func (q *reportDB) CreateMsgChain(ctx context.Context, arg database.CreateMsgChainParams) (database.Msgchain, error) {
	q.mx.Lock()
	defer q.mx.Unlock()
	q.chains = append(q.chains, arg)
	return database.Msgchain{}, ctx.Err()
}

// reportModel answers by the kind of question it is asked and records what it saw.
type reportModel struct {
	provider.Provider

	mx      sync.Mutex
	prompts []string
	answers map[string]string
	block   chan struct{}
}

func (m *reportModel) Model(pconfig.ProviderOptionsType) string { return "writer" }
func (m *reportModel) Type() provider.ProviderType              { return provider.ProviderCustom }
func (m *reportModel) GetUsage(map[string]any) pconfig.CallUsage {
	return pconfig.CallUsage{Input: 11, Output: 5}
}
func (m *reportModel) GetPriceInfo(pconfig.ProviderOptionsType) *pconfig.PriceInfo { return nil }

func (m *reportModel) CallEx(
	ctx context.Context, _ pconfig.ProviderOptionsType, chain []llms.MessageContent, _ streaming.Callback,
) (*llms.ContentResponse, error) {
	if m.block != nil {
		select {
		case <-m.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	prompt := chain[1].Parts[0].(llms.TextContent).Text
	m.mx.Lock()
	defer m.mx.Unlock()
	m.prompts = append(m.prompts, prompt)
	for marker, answer := range m.answers {
		if strings.HasPrefix(prompt, marker) {
			return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: answer}}}, nil
		}
	}
	return nil, context.Canceled // the one failure the model call does not retry
}

type reportProviders struct {
	providers.ProviderController
	model *reportModel
}

func (p *reportProviders) GetProvider(_ context.Context, name provider.ProviderName, userID int64) (provider.Provider, error) {
	if p.model == nil || name != "openai" || userID != 3 {
		return nil, errors.New("no such provider")
	}
	return p.model, nil
}

type reportEvents struct {
	subscriptions.FlowPublisher
	reports  chan database.FlowReport
	findings chan database.Finding
}

func (e *reportEvents) FlowReportAdded(_ context.Context, r database.FlowReport)   { e.reports <- r }
func (e *reportEvents) FlowReportUpdated(_ context.Context, r database.FlowReport) { e.reports <- r }
func (e *reportEvents) AttackChainChanged(context.Context)                         {}
func (e *reportEvents) FindingAdded(_ context.Context, f database.Finding)         { e.findings <- f }

type reportSubscriptions struct {
	subscriptions.SubscriptionsController
	events *reportEvents
}

func (s *reportSubscriptions) NewFlowPublisher(int64, int64) subscriptions.FlowPublisher {
	return s.events
}

var reportFlow = database.Flow{ID: 4, UserID: 3, Title: "Shop", Language: "English", ModelProviderName: "openai"}

func newReportModel() *reportModel {
	return &reportModel{answers: map[string]string{
		"Section: Executive Summary":  "The host 10.0.0.5 is exposed.",
		"Section: Scope and Approach": "Only the shop.",
		"Section: Recommendations":    "Bind parameters.",
		"<engagement_record>":         `[{"title":"Outdated TLS","severity":"medium","target":"10.0.0.5:443"}]`,
		"<instruction>":               `<section key="summary">Calmer.</section>`,
	}}
}

func newReportHarness(model *reportModel) (*reportDB, *reportEvents, ReportController) {
	db := &reportDB{}
	events := &reportEvents{reports: make(chan database.FlowReport, 10), findings: make(chan database.Finding, 10)}
	return db, events, NewReportController(db, &reportProviders{model: model}, &reportSubscriptions{events: events})
}

func settledReport(t *testing.T, events *reportEvents) database.FlowReport {
	t.Helper()
	for {
		stored := controllerReceive(t, events.reports, "the report to settle")
		if stored.Status != database.ReportStatusGenerating {
			return stored
		}
	}
}

func TestReport_CreateReport_BuildsTheDocumentAfterTheRequestIsGone(t *testing.T) {
	model := newReportModel()
	db, events, reports := newReportHarness(model)
	db.evidence = []string{"Host: shop.example.com"}
	db.findings = []database.Finding{
		{ID: 1, Title: "SQL injection", Severity: database.FindingSeverityHigh, Status: database.FindingStatusConfirmed, Target: "shop.example.com"},
		{ID: 2, Title: "Imagined", Severity: database.FindingSeverityCritical, Status: database.FindingStatusFalsePositive},
	}
	model.block = make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())

	created, err := reports.CreateReport(ctx, reportFlow, ReportRequest{Template: report.TemplateClient, Client: " Example\nLtd "})
	require.NoError(t, err)
	assert.Equal(t, database.ReportStatusGenerating, created.Status)
	assert.Equal(t, "Security Assessment: Shop", created.Title)
	assert.Equal(t, "Example Ltd", created.Client)
	assert.Equal(t, "English", created.Language)
	cancel()
	close(model.block)

	stored := settledReport(t, events)
	assert.Equal(t, database.ReportStatusReady, stored.Status)
	assert.Empty(t, stored.Error)
	assert.JSONEq(t, `{"summary":"The host 10.0.0.5 is exposed.","approach":"Only the shop.","recommendations":"Bind parameters."}`, string(stored.Narrative))
	assert.JSONEq(t, `[{"kind":"ip","value":"10.0.0.5","place":"Executive Summary"}]`, string(stored.Diagnostics))
	assert.Contains(t, stored.Content, "**Prepared by:** Acme Security")
	assert.Contains(t, stored.Content, "1. SQL injection")
	assert.NotContains(t, stored.Content, "Imagined")

	require.Len(t, db.asked, 1)
	assert.Equal(t, int64(4), db.asked[0].FlowID)
	assert.Contains(t, db.asked[0].Tools, "browser")
	assert.NotContains(t, db.asked[0].Tools, "record_finding")
	assert.NotContains(t, db.asked[0].Tools, "pentester")

	require.Len(t, db.chains, 3, "every call to the model is accounted for")
	assert.Equal(t, int64(11), db.chains[0].UsageIn)
	assert.Equal(t, database.MsgchainTypeReporter, db.chains[0].Type)
	record := model.prompts[0]
	assert.Less(t, strings.Index(record, "Scan ports"), strings.Index(record, "Write up"), "subtasks stay with their task")
	assert.Contains(t, record, "It offers TLS 1.0")
	assert.NotContains(t, record, "private musing")
}

func TestReport_CreateReport_ExtractsFindingsOnlyWhenAsked(t *testing.T) {
	for name, extract := range map[string]bool{"asked": true, "not asked": false} {
		t.Run(name, func(t *testing.T) {
			db, events, reports := newReportHarness(newReportModel())

			_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient, ExtractFindings: extract})
			require.NoError(t, err)

			stored := settledReport(t, events)
			if !extract {
				assert.Empty(t, db.findings)
				return
			}
			require.Len(t, db.findings, 1)
			assert.Equal(t, database.FindingSourceExtracted, db.findings[0].Source)
			assert.Equal(t, "Outdated TLS", controllerReceive(t, events.findings, "the new finding").Title)
			assert.Contains(t, stored.Content, "1. Outdated TLS")
		})
	}
}

func TestReport_CreateReport_IsStillMadeWithoutAModel(t *testing.T) {
	db, events, reports := newReportHarness(nil)
	db.findings = []database.Finding{{ID: 1, Title: "SQL injection", Severity: database.FindingSeverityHigh}}

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Equal(t, database.ReportStatusReady, stored.Status)
	assert.Contains(t, stored.Content, "1. SQL injection")
	assert.Contains(t, stored.Error, `the model provider "openai" of the flow is not available`)
}

func TestReport_CreateReport_SaysSoWhenTheValuesCouldNotBeChecked(t *testing.T) {
	db, events, reports := newReportHarness(newReportModel())
	db.checkErr = errors.New("statement timeout")

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Equal(t, database.ReportStatusReady, stored.Status)
	assert.Contains(t, stored.Error, "could not be checked against the flow: statement timeout")
	assert.JSONEq(t, `[]`, string(stored.Diagnostics))
}

func TestReport_CreateReport_ChecksTheValuesAgainstEveryPageOfTheFlow(t *testing.T) {
	db, events, reports := newReportHarness(newReportModel())
	db.evidence = append(slices.Repeat([]string{"nothing"}, 450), "10.0.0.5 is up")

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	assert.JSONEq(t, `[]`, string(settledReport(t, events).Diagnostics))
	require.Len(t, db.asked, 3)
	assert.Equal(t, []any{int32(3), int64(400)}, []any{db.asked[2].AfterSource, db.asked[2].AfterID})
}

func terminalCall(id int64, input, result string) database.Toolcall {
	args, _ := json.Marshal(map[string]any{"input": input, "cwd": "/work", "detach": false, "timeout": 60, "message": "m"})
	return database.Toolcall{ID: id, Name: "terminal", Status: database.ToolcallStatusFinished, Args: args, Result: result}
}

// observe stores a chain the way the agents of the flow do.
func observe(t *testing.T, db *reportDB, facts attack.Facts) {
	t.Helper()
	_, err := NewAttackRecorder(db, 4, &attackSignals{}).RecordAttackFacts(t.Context(), facts, nil, nil)
	require.NoError(t, err)
}

func TestReport_CreateReport_SaysWhatHasNoRecordedTest(t *testing.T) {
	db, events, reports := newReportHarness(newReportModel())
	observe(t, db, attack.Facts{Entities: []attack.Entity{
		{Kind: "service", Host: "10.0.0.5", Port: 22, Name: "ssh", State: "open"},
		{Kind: "service", Host: "10.0.0.5", Port: 443, Name: "https", State: "open"},
		{Kind: "endpoint", URL: "http://10.0.0.6/search"},
		{Kind: "endpoint", URL: "http://10.0.0.6/cart"},
		{Kind: "endpoint", URL: "http://10.0.0.6/long"},
		{Kind: "endpoint", URL: "http://10.0.0.6/oldest"},
		{Kind: "attempt", Name: "default password", URL: "http://10.0.0.6/admin"},
	}})
	long := terminalCall(903, "sqlmap -u http://10.0.0.6/long", "Nothing found [exit code: 0]")
	long.Summarized = true
	running := terminalCall(902, "sqlmap -u http://10.0.0.6/cart", "[exit code: 0]")
	running.Status = database.ToolcallStatusFailed
	db.commands = []database.Toolcall{long, running, terminalCall(901, "sqlmap -u http://10.0.0.6/search", "done\n[exit code: 0]")}
	for i := range int64(200) {
		db.commands = append(db.commands, terminalCall(900-i, "ls", "[exit code: 0]"))
	}
	db.commands = append(db.commands, terminalCall(1, "sqlmap -u http://10.0.0.6/oldest", "done\n[exit code: 0]"))

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateExecutive, ExtractFindings: true})
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Contains(t, stored.Content, "pages on record: 7, of which 1 with a finding, 3 with a recorded test but no finding, and 3 with no recorded test.",
		"the finding was read out of the work while the report was made")
	assert.Contains(t, stored.Content, "| Service | 10.0.0.5:22/tcp | ssh |\n"+
		"| Endpoint | http://10.0.0.6/cart |  |\n| Endpoint | http://10.0.0.6/long |  |\n\n")
	assert.Contains(t, stored.Content, "| Collect evidence | Created |")
	assert.Contains(t, string(stored.Diagnostics), `"place":"What Was Not Tested"`)
	require.Len(t, db.searched, 2)
	assert.Equal(t, database.SearchFlowToolcallsParams{
		FlowID: 4, Tool: "terminal", BeforeID: 704, MaxRows: 200, Word1: "%", Word2: "%", Word3: "%", Word4: "%", Word5: "%",
	}, db.searched[1])
}

func TestReport_CreateReport_IsStillMadeWhenTheChainCannotBeRead(t *testing.T) {
	db, events, reports := newReportHarness(newReportModel())
	db.chainErr = errors.New("statement timeout")

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Equal(t, database.ReportStatusReady, stored.Status)
	assert.Contains(t, stored.Error, "what was not tested could not be worked out: failed to get attack nodes: statement timeout")
	assert.NotContains(t, stored.Content, "on record")
	assert.NotContains(t, stored.Content, "No hosts, ports, services or pages were recorded")
}

func TestReport_CreateReport_RefusesASecondOneWhileTheFirstIsMade(t *testing.T) {
	model := newReportModel()
	model.block = make(chan struct{})
	_, events, reports := newReportHarness(model)
	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	_, err = reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.ErrorIs(t, err, ErrReportBusy)
	_, err = reports.RefreshReport(t.Context(), reportFlow, 7)
	require.ErrorIs(t, err, ErrReportBusy)

	close(model.block)
	settledReport(t, events)
}

func TestReport_CreateReport_StaysQuietWhenDeletedWhileItIsMade(t *testing.T) {
	db, events, reports := newReportHarness(nil)
	db.deleted = true

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateClient})
	require.NoError(t, err)

	controllerReceive(t, events.reports, "the new report")
	select {
	case got := <-events.reports:
		t.Fatalf("a deleted report was announced as %s", got.Status)
	case <-time.After(200 * time.Millisecond):
	}
}

func readyReport() database.FlowReport {
	return database.FlowReport{
		ID: 7, Status: database.ReportStatusReady, Template: database.ReportKindClient, Title: "Old", FlowID: 4,
		Narrative: json.RawMessage(`{"summary":"Alarming!","approach":"Only the shop."}`), Content: "old",
	}
}

func TestReport_ReviseReport_RewritesTheNarrativeOverTheCurrentFindings(t *testing.T) {
	db, events, reports := newReportHarness(newReportModel())
	db.report = readyReport()
	db.findings = []database.Finding{{ID: 1, Title: "New finding", Severity: database.FindingSeverityLow}}

	claimed, err := reports.ReviseReport(t.Context(), reportFlow, 7, "Calmer, please")
	require.NoError(t, err)
	assert.Equal(t, database.ReportStatusGenerating, claimed.Status)

	stored := settledReport(t, events)
	assert.Contains(t, stored.Content, "Calmer.")
	assert.Contains(t, stored.Content, "Only the shop.")
	assert.Contains(t, stored.Content, "New finding")
	assert.NotContains(t, stored.Content, "Alarming!")
}

func TestReport_ReviseReport_KeepsTheNarrativeWhenNothingChanged(t *testing.T) {
	model := newReportModel()
	model.answers["<instruction>"] = "NOCHANGE"
	db, events, reports := newReportHarness(model)
	db.report = readyReport()

	_, err := reports.ReviseReport(t.Context(), reportFlow, 7, "Fix the port of finding 1")
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Contains(t, stored.Content, "Alarming!")
	assert.Contains(t, stored.Error, "edit it and refresh the report")
}

func TestReport_RefreshReport_AsksNoModel(t *testing.T) {
	model := newReportModel()
	db, events, reports := newReportHarness(model)
	db.report = readyReport()
	db.findings = []database.Finding{{ID: 1, Title: "New finding", Severity: database.FindingSeverityLow}}

	_, err := reports.RefreshReport(t.Context(), reportFlow, 7)
	require.NoError(t, err)

	stored := settledReport(t, events)
	assert.Contains(t, stored.Content, "Alarming!")
	assert.Contains(t, stored.Content, "New finding")
	assert.Empty(t, model.prompts)
}

func TestReport_RefreshReport_ReportsAMissingReport(t *testing.T) {
	_, _, reports := newReportHarness(nil)

	_, err := reports.RefreshReport(t.Context(), reportFlow, 7)

	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestReport_CreateReport_KeepsACopyOfTheTemplateItWasMadeFrom(t *testing.T) {
	model := newReportModel()
	model.answers["Section: Opinion"] = "Own opinion."
	db, events, reports := newReportHarness(model)
	db.findings = []database.Finding{{ID: 1, Title: "SQL injection", Severity: database.FindingSeverityHigh}}
	layout := report.Layout{Cover: "{{flow}}: {{title}}", Sections: []report.Section{
		{ID: "op", Type: report.SectionWritten, Title: "Opinion", Prompt: "Say it.", Words: 50},
	}}

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateCustom, Layout: &layout, TemplateName: "Short"})
	require.NoError(t, err)
	stored := settledReport(t, events)
	layout.Sections[0].Title = "Edited later"

	assert.Equal(t, database.ReportKindCustom, stored.Template)
	assert.Equal(t, "Short", stored.TemplateName)
	assert.Contains(t, stored.Content, "# Shop: Security Assessment: Shop")
	assert.Contains(t, stored.Content, "## Opinion\n\nOwn opinion.")
	assert.NotContains(t, stored.Content, "SQL injection", "the template has no block of findings")
	assert.Empty(t, db.searched, "nor one of what was not tested")

	_, err = reports.RefreshReport(t.Context(), reportFlow, stored.ID)
	require.NoError(t, err)
	assert.Contains(t, settledReport(t, events).Content, "## Opinion\n\nOwn opinion.")
}

func TestReport_CreateReport_RefusesACustomReportWithoutALayout(t *testing.T) {
	db, _, reports := newReportHarness(nil)

	_, err := reports.CreateReport(t.Context(), reportFlow, ReportRequest{Template: report.TemplateCustom})

	require.ErrorContains(t, err, `unknown report template "custom"`)
	assert.Zero(t, db.report.ID)
}
