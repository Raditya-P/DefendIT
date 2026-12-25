package controller

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/kev"
	"defendit/pkg/report"
	"defendit/pkg/tools"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type findingDB struct {
	attackStore
	params database.RecordFindingParams
	stored database.Finding
}

func (q *findingDB) RecordFinding(ctx context.Context, arg database.RecordFindingParams) (database.Finding, error) {
	q.params = arg
	return q.stored, ctx.Err()
}

type findingEvents struct {
	subscriptions.FlowPublisher
	added, updated []int64
}

func (e *findingEvents) AttackChainChanged(context.Context) {}

func (e *findingEvents) FindingAdded(_ context.Context, f database.Finding) {
	e.added = append(e.added, f.ID)
}
func (e *findingEvents) FindingUpdated(_ context.Context, f database.Finding) {
	e.updated = append(e.updated, f.ID)
}

func TestFinding_RecordFinding_AnnouncesANewRowAndARepeatedOneDifferently(t *testing.T) {
	now := time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)
	created := sql.NullTime{Time: now, Valid: true}
	for name, tc := range map[string]struct {
		updated time.Time
		want    findingEvents
	}{
		"a new row":      {now, findingEvents{added: []int64{8}}},
		"a repeated row": {now.Add(time.Second), findingEvents{updated: []int64{8}}},
	} {
		t.Run(name, func(t *testing.T) {
			events := &findingEvents{}
			db := &findingDB{stored: database.Finding{ID: 8, CreatedAt: created, UpdatedAt: sql.NullTime{Time: tc.updated, Valid: true}}}
			_, err := NewFindingRecorder(db, 4, events).RecordFinding(t.Context(), report.Finding{Title: "x"}, "agent", nil, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *events)
		})
	}
}

func TestFinding_ReportFinding_NamesTheIdsKnownToBeExploited(t *testing.T) {
	listed := ReportFinding(database.Finding{Severity: database.FindingSeverityLow, Cve: "CVE-1999-0001, CVE-2024-3400"})
	assert.Equal(t, []kev.Entry{{CVE: "CVE-2024-3400", Added: "2024-04-12", Due: "2024-04-19", Ransomware: true}}, listed.KnownExploited)
	assert.Equal(t, report.SeverityLow, listed.Severity)

	assert.Empty(t, ReportFinding(database.Finding{Cve: "CVE-1999-0001"}).KnownExploited)
}

func TestFinding_RecordFinding_CleansWhatPostgresOrAOneLineFieldCannotHold(t *testing.T) {
	db := &findingDB{}
	score, task := 9.8, int64(2)

	_, err := NewFindingRecorder(db, 4, &findingEvents{}).RecordFinding(t.Context(), report.Finding{
		Title: "SQL\ninjection ", Target: "\x1b[31mhost\x1b[0m", ProofOfConcept: "a\x00b\n", Score: &score,
	}, "agent", &task, nil)

	require.NoError(t, err)
	assert.Equal(t, database.RecordFindingParams{
		Title: "SQL injection", Target: "host", ProofOfConcept: "ab\n", Source: "agent", FlowID: 4,
		CvssScore: sql.NullFloat64{Float64: 9.8, Valid: true}, TaskID: sql.NullInt64{Int64: 2, Valid: true},
	}, db.params)
}

type reviewDB struct {
	attackStore
	finding database.Finding
	applies bool
	params  database.ReviewFindingParams
}

func (q *reviewDB) ReviewFinding(ctx context.Context, arg database.ReviewFindingParams) (database.Finding, error) {
	q.params = arg
	if !q.applies {
		return database.Finding{}, sql.ErrNoRows
	}
	return q.finding, ctx.Err()
}

func (q *reviewDB) GetFlowFinding(ctx context.Context, arg database.GetFlowFindingParams) (database.Finding, error) {
	if arg.ID != q.finding.ID || arg.FlowID != 4 {
		return database.Finding{}, sql.ErrNoRows
	}
	return q.finding, ctx.Err()
}

func TestFinding_ReviewFinding_AnnouncesAChangeAndSaysWhyThereIsNone(t *testing.T) {
	recorded := database.Finding{ID: 8, SubtaskID: sql.NullInt64{Int64: 3, Valid: true}}
	for name, tc := range map[string]struct {
		id, subtask int64
		applies     bool
		changed     bool
		wantErr     error
		events      findingEvents
	}{
		"an open finding of the subtask": {id: 8, subtask: 3, applies: true, changed: true, events: findingEvents{updated: []int64{8}}},
		"one that stays as it is":        {id: 8, subtask: 3},
		"one of another subtask":         {id: 8, subtask: 5, wantErr: tools.ErrNotOfSubtask},
		"one that does not exist":        {id: 9, subtask: 3, wantErr: tools.ErrNotOfSubtask},
	} {
		t.Run(name, func(t *testing.T) {
			events := &findingEvents{}
			db := &reviewDB{finding: recorded, applies: tc.applies}

			_, changed, err := NewFindingRecorder(db, 4, events).
				ReviewFinding(t.Context(), tc.id, tc.subtask, database.FindingStatusConfirmed, "n\x00ote")

			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.changed, changed)
			assert.Equal(t, tc.events, *events)
			assert.Equal(t, database.ReviewFindingParams{
				ID: tc.id, FlowID: 4, SubtaskID: tc.subtask, Status: "confirmed", Note: "note",
			}, db.params)
		})
	}
}
