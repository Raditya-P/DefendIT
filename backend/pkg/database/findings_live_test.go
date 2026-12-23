//go:build postgres

package database_test

import (
	"database/sql"
	"testing"
	"time"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindings_RecordFinding_UpdatesTheSameWeaknessUntilTheUserEditsIt(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	record := func(params database.RecordFindingParams) database.Finding {
		t.Helper()
		params.FlowID, params.Source = flowID, database.FindingSourceAgent
		stored, err := q.RecordFinding(t.Context(), params)
		require.NoError(t, err)
		return stored
	}

	first := record(database.RecordFindingParams{Title: "SQL injection", Target: "Shop", Severity: "low", Impact: "Full read", Cwe: "CWE-89"})
	assert.True(t, first.CreatedAt.Time.Equal(first.UpdatedAt.Time), "a new row carries one timestamp")

	second := record(database.RecordFindingParams{Title: "sql INJECTION", Target: "shop", Severity: "high", Description: "Raw query"})
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, database.FindingSeverityHigh, second.Severity)
	assert.Equal(t, "Raw query", second.Description)
	assert.Equal(t, "Full read", second.Impact, "an empty field keeps what is known")
	assert.True(t, second.UpdatedAt.Time.After(second.CreatedAt.Time))

	other := record(database.RecordFindingParams{Title: "SQL injection", Target: "Blog", Severity: "low"})
	assert.NotEqual(t, first.ID, other.ID)

	_, err := q.UpdateFinding(t.Context(), database.UpdateFindingParams{
		ID: first.ID, FlowID: flowID, Title: "SQL injection", Target: "Shop", Severity: "medium", Status: "confirmed",
	})
	require.NoError(t, err)
	third := record(database.RecordFindingParams{Title: "SQL injection", Target: "Shop", Severity: "critical", Impact: "Agent text"})
	assert.True(t, third.Edited)
	assert.Equal(t, database.FindingSeverityMedium, third.Severity)
	assert.Empty(t, third.Impact)

	listed, err := q.GetFlowFindings(t.Context(), flowID)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, []int64{first.ID, other.ID}, []int64{listed[0].ID, listed[1].ID}, "worst first")
}

func TestFindings_GetFlowEvidence_PagesThroughOnlyWhatTheFlowSaw(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	userID := seedUser(t, db)
	flowID, otherID := seedFlow(t, db, userID, time.Now()), seedFlow(t, db, userID, time.Now())
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO tasks (title, input, flow_id) VALUES ('t', 'Test Shop.Example.com', $1)`, flowID)
	exec(`INSERT INTO msglogs (type, message, flow_id) VALUES ('input', 'also 10.0.0.7', $1), ('thoughts', 'maybe 10.0.0.8', $1)`, flowID)
	exec(`WITH c AS (INSERT INTO containers (type, name, image, status, flow_id) VALUES ('primary', 'c', 'i', 'running', $1) RETURNING id)
	      INSERT INTO termlogs (type, text, container_id, flow_id) SELECT 'stdout', E'open 10.0.0.\x1b[31m12\x1b[0m', id, $1 FROM c`, flowID)
	exec(`INSERT INTO toolcalls (call_id, status, name, args, result, flow_id) VALUES
	      ('1', 'finished', 'browser', '{}', 'link /admin/login', $1),
	      ('2', 'finished', 'pentester', '{}', 'found 10.0.0.9', $1),
	      ('3', 'finished', 'mcp__burp__get_sitemap', '{}', 'GET /api/v1', $1),
	      ('4', 'finished', 'use_skill', '{}', 'for example 10.0.0.11', $1)`, flowID)
	exec(`INSERT INTO tasks (title, input, flow_id) VALUES ('t', '10.0.0.10', $1)`, otherID)

	page := database.GetFlowEvidenceParams{FlowID: flowID, Tools: []string{"browser"}, PageSize: 3}
	first, err := q.GetFlowEvidence(t.Context(), page)
	require.NoError(t, err)
	require.Len(t, first, 3)
	page.AfterSource, page.AfterID = first[2].Source, first[2].ID
	second, err := q.GetFlowEvidence(t.Context(), page)
	require.NoError(t, err)

	var bodies []string
	for _, row := range append(first, second...) {
		bodies = append(bodies, row.Body)
	}
	assert.Equal(t, []string{
		"Test Shop.Example.com", "also 10.0.0.7", "open 10.0.0.\x1b[31m12\x1b[0m", "link /admin/login", "GET /api/v1",
	}, bodies, "no thought or result of a model, nothing of another flow")
}

func TestFindings_ReviewFinding_RatesOnlyAnOpenUneditedFindingOfTheSubtask(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	var taskID, subtaskID, otherSubtaskID int64
	require.NoError(t, db.QueryRow(`INSERT INTO tasks (title, input, flow_id) VALUES ('t', 'i', $1) RETURNING id`, flowID).Scan(&taskID))
	for _, id := range []*int64{&subtaskID, &otherSubtaskID} {
		require.NoError(t, db.QueryRow(
			`INSERT INTO subtasks (title, description, task_id) VALUES ('s', 'd', $1) RETURNING id`, taskID).Scan(id))
	}
	record := func(title, proof string) database.Finding {
		t.Helper()
		stored, err := q.RecordFinding(t.Context(), database.RecordFindingParams{
			Title: title, Target: "shop", Severity: "low", Source: database.FindingSourceAgent, ProofOfConcept: proof,
			FlowID: flowID, TaskID: database.Int64ToNullInt64(&taskID), SubtaskID: database.Int64ToNullInt64(&subtaskID),
		})
		require.NoError(t, err)
		return stored
	}
	review := func(finding database.Finding, flow, subtask int64) (database.Finding, error) {
		return q.ReviewFinding(t.Context(), database.ReviewFindingParams{
			ID: finding.ID, FlowID: flow, SubtaskID: subtask, Status: database.FindingStatusFalsePositive, Note: "Not true.",
		})
	}

	proven := record("with proof", "```\ncurl\n```")
	_, err := review(proven, flowID, otherSubtaskID)
	assert.ErrorIs(t, err, sql.ErrNoRows, "another subtask")
	_, err = review(proven, flowID+1, subtaskID)
	assert.ErrorIs(t, err, sql.ErrNoRows, "another flow")

	reviewed, err := review(proven, flowID, subtaskID)
	require.NoError(t, err)
	assert.Equal(t, database.FindingStatusFalsePositive, reviewed.Status)
	assert.Equal(t, "```\ncurl\n```\n\nNot true.", reviewed.ProofOfConcept)
	assert.False(t, reviewed.Edited, "a verdict of the check is not an edit of a person")
	_, err = review(proven, flowID, subtaskID)
	assert.ErrorIs(t, err, sql.ErrNoRows, "it has a status")

	bare, err := review(record("without proof", ""), flowID, subtaskID)
	require.NoError(t, err)
	assert.Equal(t, "Not true.", bare.ProofOfConcept)

	edited := record("edited", "")
	_, err = q.UpdateFinding(t.Context(), database.UpdateFindingParams{
		ID: edited.ID, FlowID: flowID, Title: "edited", Target: "shop", Severity: "low", Status: "open",
	})
	require.NoError(t, err)
	_, err = review(edited, flowID, subtaskID)
	assert.ErrorIs(t, err, sql.ErrNoRows, "a person has edited it")
}
