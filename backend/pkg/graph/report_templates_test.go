package graph

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/graph/model"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type templatesDB struct {
	reportsDB

	templates []database.ReportTemplate
}

func (q *templatesDB) GetUserReportTemplates(ctx context.Context, userID int64) ([]database.ReportTemplate, error) {
	var rows []database.ReportTemplate
	for _, row := range q.templates {
		if row.UserID == userID {
			rows = append(rows, row)
		}
	}
	return rows, ctx.Err()
}

func (q *templatesDB) GetUserReportTemplate(ctx context.Context, arg database.GetUserReportTemplateParams) (database.ReportTemplate, error) {
	return ownedRow(ctx, q.templates, func(row database.ReportTemplate) bool { return row.ID == arg.ID && row.UserID == arg.UserID })
}

func (q *templatesDB) CreateReportTemplate(ctx context.Context, arg database.CreateReportTemplateParams) (database.ReportTemplate, error) {
	for _, row := range q.templates {
		if row.UserID == arg.UserID && row.Name == arg.Name {
			return database.ReportTemplate{}, &pq.Error{Code: "23505"}
		}
	}
	row := database.ReportTemplate{
		ID: int64(len(q.templates) + 10), Name: arg.Name, Description: arg.Description, Layout: arg.Layout, Revision: 1, UserID: arg.UserID,
	}
	q.templates = append(q.templates, row)
	return row, ctx.Err()
}

func (q *templatesDB) UpdateReportTemplate(ctx context.Context, arg database.UpdateReportTemplateParams) (database.ReportTemplate, error) {
	for i, row := range q.templates {
		if row.ID == arg.ID && row.UserID == arg.UserID && row.Revision == arg.Revision {
			q.templates[i].Name, q.templates[i].Layout, q.templates[i].Revision = arg.Name, arg.Layout, row.Revision+1
			return q.templates[i], ctx.Err()
		}
	}
	return database.ReportTemplate{}, sql.ErrNoRows
}

func (q *templatesDB) DeleteUserReportTemplate(ctx context.Context, arg database.DeleteUserReportTemplateParams) (database.ReportTemplate, error) {
	row, err := q.GetUserReportTemplate(ctx, database.GetUserReportTemplateParams(arg))
	return row, err
}

func templatesResolver(db *templatesDB) (*Resolver, *graphReports) {
	resolver, reports := reportsResolver(&db.reportsDB)
	resolver.DB = db
	return resolver, reports
}

var templatePrivileges = []string{"settings.report_templates.view", "settings.report_templates.edit", "flows.edit"}

func templateInput(name string) model.ReportTemplateInput {
	high := model.FindingSeverity("high")
	return model.ReportTemplateInput{Name: name, Accent: "#112233", Sections: []*model.ReportSectionInput{
		{Type: "written", Title: "Intro", Prompt: "Introduce.", Words: 90, Shows: []model.ReportSectionData{"scope"}, When: "severity", WhenSeverity: &high},
	}}
}

func TestReportTemplates_CreateReportTemplate_StoresWhatTheListShowsAfterTheShippedOnes(t *testing.T) {
	db := &templatesDB{}
	resolver, _ := templatesResolver(db)
	ctx := graphSessionContext(templatePrivileges...)

	created, err := resolver.Mutation().CreateReportTemplate(ctx, templateInput(" Mine "))
	require.NoError(t, err)
	listed, err := resolver.Query().ReportTemplates(ctx)
	require.NoError(t, err)

	require.Len(t, listed, 4)
	assert.Equal(t, []int64{-1, -2, -3, 10}, []int64{listed[0].ID, listed[1].ID, listed[2].ID, listed[3].ID})
	assert.Equal(t, model.ReportTemplate("client"), listed[0].Template)
	assert.Equal(t, created, listed[3])
	assert.Equal(t, "Mine", created.Name)
	section := created.Sections[0]
	assert.Equal(t, "s0", section.ID)
	assert.Equal(t, model.ReportSectionCondition("severity"), section.When)
	assert.Equal(t, model.FindingSeverity("high"), *section.WhenSeverity)
	assert.Equal(t, []model.ReportSectionData{"scope"}, section.Shows)
}

func TestReportTemplates_CreateReportTemplate_RefusesBadInputAndMoreThanAHundred(t *testing.T) {
	db := &templatesDB{}
	resolver, _ := templatesResolver(db)
	ctx := graphSessionContext(templatePrivileges...)

	bad := templateInput("x")
	bad.Sections[0].Prompt = ""
	_, err := resolver.Mutation().CreateReportTemplate(ctx, bad)
	require.ErrorContains(t, err, "the prompt is required")

	_, err = resolver.Mutation().CreateReportTemplate(ctx, templateInput("Mine"))
	require.NoError(t, err)
	_, err = resolver.Mutation().CreateReportTemplate(ctx, templateInput("Mine"))
	require.ErrorContains(t, err, "already have a report template with this name")

	for range 99 {
		db.templates = append(db.templates, database.ReportTemplate{UserID: 1})
	}
	_, err = resolver.Mutation().CreateReportTemplate(ctx, templateInput("One more"))
	require.ErrorContains(t, err, "at most 100 report templates")
}

func TestReportTemplates_UpdateReportTemplate_RefusesAStaleRevision(t *testing.T) {
	db := &templatesDB{}
	resolver, _ := templatesResolver(db)
	ctx := graphSessionContext(templatePrivileges...)
	created, err := resolver.Mutation().CreateReportTemplate(ctx, templateInput("Mine"))
	require.NoError(t, err)

	saved, err := resolver.Mutation().UpdateReportTemplate(ctx, created.ID, 1, templateInput("Renamed"))
	require.NoError(t, err)
	assert.Equal(t, 2, saved.Revision)

	_, err = resolver.Mutation().UpdateReportTemplate(ctx, created.ID, 1, templateInput("Overwrite"))
	require.ErrorIs(t, err, errTemplateChanged)
	assert.Equal(t, "Renamed", db.templates[0].Name)
}

func TestReportTemplates_DeleteReportTemplate_ReachesOnlyTheOwnersTemplate(t *testing.T) {
	db := &templatesDB{templates: []database.ReportTemplate{{ID: 10, UserID: 2, Name: "Theirs", Layout: []byte(`{}`)}}}
	resolver, _ := templatesResolver(db)
	ctx := graphSessionContext(append(templatePrivileges, "settings.report_templates.admin")...)

	_, err := resolver.Mutation().DeleteReportTemplate(ctx, 10)
	require.ErrorIs(t, err, errTemplateGone)
	_, err = resolver.Query().ExportReportTemplate(ctx, 10)
	require.ErrorIs(t, err, errTemplateGone)
}

func TestReportTemplates_ImportReportTemplate_AddsAnExportedOneUnderAFreeName(t *testing.T) {
	db := &templatesDB{}
	resolver, _ := templatesResolver(db)
	ctx := graphSessionContext(templatePrivileges...)

	file, err := resolver.Query().ExportReportTemplate(ctx, -3)
	require.NoError(t, err)
	assert.Contains(t, file, `"version": 1`)
	first, err := resolver.Mutation().ImportReportTemplate(ctx, file)
	require.NoError(t, err)
	second, err := resolver.Mutation().ImportReportTemplate(ctx, file)
	require.NoError(t, err)

	assert.Equal(t, "Executive summary", first.Name)
	assert.Equal(t, "Executive summary (2)", second.Name)
	assert.Equal(t, "Summary for Leadership", second.Sections[0].Title)

	_, err = resolver.Mutation().ImportReportTemplate(ctx, strings.Replace(file, `"words": 200`, `"words": 5`, 1))
	require.ErrorContains(t, err, "30 to 2000 words")
	_, err = resolver.Mutation().ImportReportTemplate(ctx, `{"version": 9}`)
	require.ErrorContains(t, err, "version 9")
	assert.Len(t, db.templates, 2)
}

func TestReportTemplates_Privileges_GateEveryOperation(t *testing.T) {
	resolver, _ := templatesResolver(&templatesDB{})
	view := graphSessionContext("settings.report_templates.view")
	none := graphSessionContext("flows.view")

	for name, call := range map[string]func() error{
		"list":   func() error { _, err := resolver.Query().ReportTemplates(none); return err },
		"export": func() error { _, err := resolver.Query().ExportReportTemplate(none, -1); return err },
		"create": func() error { _, err := resolver.Mutation().CreateReportTemplate(view, templateInput("x")); return err },
		"update": func() error {
			_, err := resolver.Mutation().UpdateReportTemplate(view, 1, 1, templateInput("x"))
			return err
		},
		"delete": func() error { _, err := resolver.Mutation().DeleteReportTemplate(view, 1); return err },
		"import": func() error { _, err := resolver.Mutation().ImportReportTemplate(view, "{}"); return err },
	} {
		require.ErrorIs(t, call(), ErrForbidden, name)
	}
}

func TestReportTemplates_CreateFlowReport_CopiesTheCallersTemplate(t *testing.T) {
	db := &templatesDB{templates: []database.ReportTemplate{
		{ID: 10, UserID: 1, Name: "Mine", Layout: []byte(`{"sections":[{"id":"a","type":"text","title":"A","body":"x"}]}`)},
		{ID: 11, UserID: 2, Name: "Theirs", Layout: []byte(`{}`)},
	}}
	resolver, reports := templatesResolver(db)
	ctx := graphSessionContext(templatePrivileges...)
	create := func(ctx context.Context, template model.ReportTemplate, id *int64) error {
		_, err := resolver.Mutation().CreateFlowReport(ctx, 5, model.CreateFlowReportInput{Template: template, TemplateID: id})
		return err
	}
	mine, theirs := int64(10), int64(11)

	require.NoError(t, create(ctx, "custom", &mine))
	require.Len(t, reports.requests, 1)
	assert.Equal(t, "Mine", reports.requests[0].TemplateName)
	assert.Equal(t, "A", reports.requests[0].Layout.Sections[0].Title)

	require.ErrorIs(t, create(ctx, "custom", &theirs), errTemplateGone)
	require.ErrorContains(t, create(ctx, "custom", nil), "choose the template")
	require.ErrorContains(t, create(ctx, "client", &mine), "custom template only")
	require.ErrorIs(t, create(graphSessionContext("flows.edit"), "custom", &mine), ErrForbidden)
	assert.Len(t, reports.requests, 1)
}
