//go:build postgres

package database_test

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/sqlc-dev/pqtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportTemplates_UpdateReportTemplate_AppliesOnlyToTheRevisionThatWasRead(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	owner, stranger := seedUser(t, db), int64(1)
	created, err := q.CreateReportTemplate(t.Context(), database.CreateReportTemplateParams{
		Name: "b", Layout: json.RawMessage(`{"sections":[]}`), UserID: owner,
	})
	require.NoError(t, err)
	_, err = q.CreateReportTemplate(t.Context(), database.CreateReportTemplateParams{Name: "A", Layout: json.RawMessage(`{}`), UserID: owner})
	require.NoError(t, err)
	_, err = q.CreateReportTemplate(t.Context(), database.CreateReportTemplateParams{Name: "A", Layout: json.RawMessage(`{}`), UserID: owner})
	require.ErrorContains(t, err, "report_templates_user_id_name_unique")

	update := database.UpdateReportTemplateParams{Name: "c", Layout: json.RawMessage(`{}`), ID: created.ID, UserID: owner, Revision: 1}
	stale := update
	update.UserID = stranger
	_, err = q.UpdateReportTemplate(t.Context(), update)
	require.ErrorIs(t, err, sql.ErrNoRows)
	saved, err := q.UpdateReportTemplate(t.Context(), stale)
	require.NoError(t, err)
	assert.Equal(t, int32(2), saved.Revision)
	_, err = q.UpdateReportTemplate(t.Context(), stale)
	require.ErrorIs(t, err, sql.ErrNoRows)

	listed, err := q.GetUserReportTemplates(t.Context(), owner)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, []string{"A", "c"}, []string{listed[0].Name, listed[1].Name})
	_, err = q.DeleteUserReportTemplate(t.Context(), database.DeleteUserReportTemplateParams{ID: created.ID, UserID: stranger})
	require.ErrorIs(t, err, sql.ErrNoRows)
}

func TestReportTemplates_CreateFlowReport_StoresTheLayoutOfACustomTemplate(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())

	custom, err := q.CreateFlowReport(t.Context(), database.CreateFlowReportParams{
		Template: database.ReportKindCustom, Title: "T", FlowID: flowID, TemplateName: "Board",
		Layout: pqtype.NullRawMessage{RawMessage: json.RawMessage(`{"footer":"F"}`), Valid: true},
	})
	require.NoError(t, err)
	old, err := q.CreateFlowReport(t.Context(), database.CreateFlowReportParams{Template: database.ReportKindClient, Title: "T", FlowID: flowID})
	require.NoError(t, err)

	assert.Equal(t, "Board", custom.TemplateName)
	assert.JSONEq(t, `{"footer":"F"}`, string(custom.Layout.RawMessage))
	assert.False(t, old.Layout.Valid)
}
