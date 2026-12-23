//go:build postgres

package database_test

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFlowReports_FailInterruptedFlowReports_KeepsAReportThatHasContent(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	create := func() database.FlowReport {
		t.Helper()
		created, err := q.CreateFlowReport(t.Context(), database.CreateFlowReportParams{Template: "client", Title: "T", FlowID: flowID})
		require.NoError(t, err)
		return created
	}
	claim := func(id int64) error {
		_, err := q.ClaimFlowReport(t.Context(), database.ClaimFlowReportParams{ID: id, FlowID: flowID})
		return err
	}

	unfinished, revised := create(), create()
	require.ErrorIs(t, claim(revised.ID), sql.ErrNoRows, "a report being made cannot be claimed")
	_, err := q.FinishFlowReport(t.Context(), database.FinishFlowReportParams{
		ID: revised.ID, Content: "# T", Narrative: json.RawMessage(`{"summary":"s"}`), Diagnostics: json.RawMessage(`[]`),
	})
	require.NoError(t, err)
	require.NoError(t, claim(revised.ID))
	require.ErrorIs(t, claim(revised.ID), sql.ErrNoRows)

	require.NoError(t, q.FailInterruptedFlowReports(t.Context(), "restarted"))

	listed, err := q.GetFlowReports(t.Context(), flowID)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, revised.ID, listed[0].ID, "newest first")
	assert.Equal(t, database.ReportStatusReady, listed[0].Status)
	assert.Equal(t, "# T", listed[0].Content)
	assert.Equal(t, "restarted", listed[0].Error)
	assert.Equal(t, unfinished.ID, listed[1].ID)
	assert.Equal(t, database.ReportStatusFailed, listed[1].Status)
}
