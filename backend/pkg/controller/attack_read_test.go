package controller

import (
	"context"
	"testing"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type attackReadDB struct {
	reportDB
	gone bool
}

func (q *attackReadDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if q.gone {
		return database.Flow{}, context.Canceled
	}
	return database.Flow{ID: id}, ctx.Err()
}

func newAttackReadHarness(model *reportModel) (*attackReadDB, *attackSignals, AttackReader) {
	db, signals := &attackReadDB{}, &attackSignals{}
	return db, signals, NewAttackReader(db, &reportProviders{model: model}, &attackSubscriptions{events: signals})
}

type attackSubscriptions struct {
	reportSubscriptions
	events *attackSignals
}

func (s *attackSubscriptions) NewFlowPublisher(int64, int64) subscriptions.FlowPublisher {
	return s.events
}

func settledReading(t *testing.T, reader AttackReader, flowID int64) string {
	t.Helper()
	var failure string
	require.Eventually(t, func() bool {
		reading, last := reader.State(flowID)
		failure = last
		return !reading
	}, 10*time.Second, 5*time.Millisecond, "the reading does not finish")
	return failure
}

func TestAttackRead_Read_StoresFindingsScansAndWhatTheModelSays(t *testing.T) {
	model := &reportModel{
		block: make(chan struct{}),
		answers: map[string]string{
			"Already known ids:": `{"entities":[{"ref":"a","kind":"access","host":"10.0.0.9","account":"root"}],` +
				`"relations":[{"from":"vulnerability:weak tls @ 10.0.0.9","relation":"yields_access","to":"a"}]}`,
		},
	}
	db, signals, reader := newAttackReadHarness(model)
	db.findings = []database.Finding{{ID: 1, Title: "Weak TLS", Severity: "low", Status: "open", Target: "10.0.0.9"}}
	db.evidence = []string{"Nmap scan report for 10.0.0.9\n443/tcp open https\n"}
	ctx, cancel := context.WithCancel(t.Context())

	require.NoError(t, reader.Read(ctx, reportFlow))
	require.ErrorIs(t, reader.Read(ctx, reportFlow), ErrAttackReadBusy)
	cancel()
	close(model.block)

	assert.Empty(t, settledReading(t, reader, reportFlow.ID))
	chain := db.chainText()
	assert.Contains(t, chain, "port:10.0.0.9:443/tcp")
	assert.Contains(t, chain, "vulnerability:weak tls @ 10.0.0.9 -yields_access-> access:root@10.0.0.9")
	assert.GreaterOrEqual(t, signals.count.Load(), int64(3))
	assert.Equal(t, []string{"browser"}, db.asked[0].Tools)
	require.Len(t, model.prompts, 1)
	assert.Contains(t, model.prompts[0], "service:10.0.0.9:443/tcp")
	assert.Contains(t, model.prompts[0], "443/tcp open https")
	assert.Contains(t, model.prompts[0], "Result: One hit")
}

func TestAttackRead_Read_KeepsWhatNeedsNoModelWhenTheModelFails(t *testing.T) {
	db, _, reader := newAttackReadHarness(&reportModel{})
	db.evidence = []string{"Nmap scan report for 10.0.0.9\n443/tcp open https\n"}

	require.NoError(t, reader.Read(t.Context(), reportFlow))

	assert.Contains(t, settledReading(t, reader, reportFlow.ID), "part 1 of 1")
	assert.Contains(t, db.chainText(), "port:10.0.0.9:443/tcp")
	require.NoError(t, reader.Read(t.Context(), reportFlow), "a failed reading can be repeated")
	settledReading(t, reader, reportFlow.ID)
}

func TestAttackRead_Read_StopsWhenTheFlowIsDeleted(t *testing.T) {
	model := &reportModel{}
	db, _, reader := newAttackReadHarness(model)
	db.gone = true

	require.NoError(t, reader.Read(t.Context(), reportFlow))

	assert.Contains(t, settledReading(t, reader, reportFlow.ID), "the flow is gone")
	assert.Empty(t, model.prompts)
}
