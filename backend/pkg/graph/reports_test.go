package graph

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"

	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type reportsDB struct {
	graphDB

	updated  *database.UpdateFindingParams
	branding *database.SaveReportBrandingParams
	err      error
}

func (q *reportsDB) UpdateFinding(ctx context.Context, arg database.UpdateFindingParams) (database.Finding, error) {
	q.updated = &arg
	if q.err != nil {
		return database.Finding{}, q.err
	}
	return database.Finding{ID: arg.ID, FlowID: arg.FlowID, Title: arg.Title, Severity: arg.Severity, CvssScore: arg.CvssScore, Edited: true}, ctx.Err()
}

func (q *reportsDB) DeleteFinding(ctx context.Context, arg database.DeleteFindingParams) (database.Finding, error) {
	if arg.ID != 6 {
		return database.Finding{}, sql.ErrNoRows
	}
	return database.Finding{ID: arg.ID, FlowID: arg.FlowID}, ctx.Err()
}

func (q *reportsDB) DeleteFlowReport(ctx context.Context, arg database.DeleteFlowReportParams) (database.FlowReport, error) {
	return database.FlowReport{ID: arg.ID, FlowID: arg.FlowID, Diagnostics: []byte(`[]`)}, ctx.Err()
}

func (q *reportsDB) SaveReportBranding(ctx context.Context, arg database.SaveReportBrandingParams) (database.ReportBranding, error) {
	q.branding = &arg
	return database.ReportBranding{UserID: arg.UserID, Company: arg.Company, Accent: arg.Accent, Footer: arg.Footer, Logo: arg.Logo}, ctx.Err()
}

func (q *reportsDB) GetReportBranding(context.Context, int64) (database.ReportBranding, error) {
	return database.ReportBranding{}, sql.ErrNoRows
}

type graphReports struct {
	controller.ReportController
	requests []controller.ReportRequest
}

func (r *graphReports) CreateReport(ctx context.Context, flow database.Flow, request controller.ReportRequest) (database.FlowReport, error) {
	r.requests = append(r.requests, request)
	return database.FlowReport{ID: 7, FlowID: flow.ID, Status: "generating", Diagnostics: []byte(`[]`)}, ctx.Err()
}

func reportsResolver(db *reportsDB) (*Resolver, *graphReports) {
	reports := &graphReports{}
	db.flowOwner = 1
	resolver := graphResolver(&db.graphDB)
	resolver.DB, resolver.Reports = db, reports
	return resolver, reports
}

func validFinding() model.UpdateFindingInput {
	return model.UpdateFindingInput{Title: "SQL injection", Severity: "low", Status: "confirmed", Target: "shop"}
}

func TestReports_UpdateFinding_RatesByTheVectorAndTellsTheSubscribers(t *testing.T) {
	db := &reportsDB{}
	resolver, _ := reportsResolver(db)
	ctx, cancel := context.WithCancel(graphSessionContext("flows.edit"))
	defer cancel()
	events, err := resolver.Subscriptions.NewFlowSubscriber(1, 5).FindingUpdated(ctx)
	require.NoError(t, err)
	input := validFinding()
	input.CvssVector = " CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H "

	got, err := resolver.Mutation().UpdateFinding(ctx, 5, 6, input)

	require.NoError(t, err)
	assert.Equal(t, model.FindingSeverity("critical"), got.Severity)
	assert.InDelta(t, 9.8, *got.CvssScore, 0)
	assert.Equal(t, "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", db.updated.CvssVector)
	assert.Equal(t, int64(6), (<-events).ID)
}

func TestReports_UpdateFinding_RefusesWhatCannotBeStored(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*model.UpdateFindingInput)
		want   string
	}{
		"a blank title":        {func(i *model.UpdateFindingInput) { i.Title = " \n " }, "title is required"},
		"an unscorable vector": {func(i *model.UpdateFindingInput) { i.CvssVector = "CVSS:3.1/AV:N" }, "the CVSS vector cannot be scored"},
		"a huge description": {
			func(i *model.UpdateFindingInput) { i.Description = strings.Repeat("a", 100_001) }, "description must not exceed 100000 characters",
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := &reportsDB{}
			resolver, _ := reportsResolver(db)
			input := validFinding()
			tc.change(&input)
			_, err := resolver.Mutation().UpdateFinding(graphSessionContext("flows.edit"), 5, 6, input)
			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, db.updated)
		})
	}
}

func TestReports_UpdateFinding_NamesTheConflictWithAnotherFinding(t *testing.T) {
	resolver, _ := reportsResolver(&reportsDB{err: &pq.Error{Code: "23505"}})

	_, err := resolver.Mutation().UpdateFinding(graphSessionContext("flows.edit"), 5, 6, validFinding())

	require.EqualError(t, err, "another finding of this flow already has this title and target")
}

func TestReports_DeleteFinding_ReportsAMissingRow(t *testing.T) {
	resolver, _ := reportsResolver(&reportsDB{})

	_, err := resolver.Mutation().DeleteFinding(graphSessionContext("flows.edit"), 5, 99)

	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestReports_CreateFlowReport_PassesTheRequestOn(t *testing.T) {
	resolver, reports := reportsResolver(&reportsDB{})

	got, err := resolver.Mutation().CreateFlowReport(graphSessionContext("flows.edit"), 5, model.CreateFlowReportInput{
		Template: "executive", Client: strPtr("Example Ltd"), ExtractFindings: true,
	})

	require.NoError(t, err)
	assert.Equal(t, model.ReportStatus("generating"), got.Status)
	assert.Equal(t, []controller.ReportRequest{{Template: "executive", Client: "Example Ltd", ExtractFindings: true}}, reports.requests)

	_, err = resolver.Mutation().CreateFlowReport(graphSessionContext("flows.edit"), 5, model.CreateFlowReportInput{
		Template: "client", Title: strPtr(strings.Repeat("a", 301)),
	})
	require.ErrorContains(t, err, "title must not exceed 300 characters")
	assert.Len(t, reports.requests, 1)
}

func logoURL(t *testing.T, width, height int) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, png.Encode(&out, image.NewGray(image.Rect(0, 0, width, height))))
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

func TestReports_UpdateReportBranding_ReturnsTheLogoItStored(t *testing.T) {
	db := &reportsDB{}
	resolver, _ := reportsResolver(db)
	logo := logoURL(t, 20, 10)

	got, err := resolver.Mutation().UpdateReportBranding(graphSessionContext("flows.edit"), model.UpdateReportBrandingInput{
		Company: " Acme ", Accent: "#0F766E", Footer: "Confidential", Logo: &logo,
	})

	require.NoError(t, err)
	assert.Equal(t, &model.ReportBranding{Company: "Acme", Accent: "#0F766E", Footer: "Confidential", Logo: &logo}, got)
	assert.Equal(t, int64(1), db.branding.UserID)
}

func TestReports_UpdateReportBranding_RefusesWhatADocumentCannotCarry(t *testing.T) {
	for name, tc := range map[string]struct {
		input model.UpdateReportBrandingInput
		want  string
	}{
		"a named colour":   {model.UpdateReportBrandingInput{Accent: "red"}, "accent colour must look like"},
		"an SVG":           {model.UpdateReportBrandingInput{Logo: strPtr("data:image/svg+xml;base64,PHN2Zy8+")}, "must be a PNG or JPEG image"},
		"a remote address": {model.UpdateReportBrandingInput{Logo: strPtr("https://evil.example/logo.png")}, "must be a base64 data URL"},
		"broken base64":    {model.UpdateReportBrandingInput{Logo: strPtr("data:image/png;base64,@@")}, "not valid base64"},
		"a huge file": {
			model.UpdateReportBrandingInput{Logo: strPtr("data:image/png;base64," + strings.Repeat("A", 800_000))}, "must not exceed 512 KB",
		},
		"a huge picture": {model.UpdateReportBrandingInput{Logo: strPtr(logoURL(t, 5000, 1))}, "must not exceed 4096 pixels"},
	} {
		t.Run(name, func(t *testing.T) {
			db := &reportsDB{}
			resolver, _ := reportsResolver(db)
			_, err := resolver.Mutation().UpdateReportBranding(graphSessionContext("flows.edit"), tc.input)
			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, db.branding)
		})
	}
}

func TestReports_ReportBranding_IsEmptyUntilSaved(t *testing.T) {
	resolver, _ := reportsResolver(&reportsDB{})

	got, err := resolver.Query().ReportBranding(graphSessionContext("flows.view"))

	require.NoError(t, err)
	assert.Equal(t, &model.ReportBranding{}, got)
}
