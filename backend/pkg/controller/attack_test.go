package controller

import (
	"context"
	"errors"
	"testing"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/database"
	"defendit/pkg/tools"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var attackPort = attack.Facts{Entities: []attack.Entity{{Kind: "port", Host: "10.0.0.5", Port: 22}}}

func TestAttack_RecordAttackFacts_SignalsOnlyWhatChangedTheChain(t *testing.T) {
	store, signals := &attackStore{}, &attackSignals{}
	recorder := NewAttackRecorder(store, 4, signals)

	recorded, err := recorder.RecordAttackFacts(t.Context(), attackPort, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"host:10.0.0.5", "port:10.0.0.5:22/tcp"}, recorded.IDs)
	assert.Equal(t, 1, recorded.Edges)
	assert.Equal(t, []string{
		"host:10.0.0.5", "host:10.0.0.5 -has_port-> port:10.0.0.5:22/tcp", "port:10.0.0.5:22/tcp",
	}, store.chainText())
	assert.Equal(t, int64(1), signals.count.Load())

	_, err = recorder.RecordAttackFacts(t.Context(), attack.Facts{}, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1), signals.count.Load())
}

func TestAttack_Record_RefusesWhatExceedsTheBoundsButUpdatesWhatIsStored(t *testing.T) {
	store := &attackStore{}
	recorder := NewAttackRecorder(store, 4, &attackSignals{})
	_, err := recorder.RecordAttackFacts(t.Context(), attackPort, nil, nil)
	require.NoError(t, err)

	store.extraNodes = 5000 - 2
	recorded, err := recorder.RecordAttackFacts(t.Context(), attack.Facts{Entities: []attack.Entity{
		{Kind: "port", Host: "10.0.0.5", Port: 22},
		{Kind: "port", Host: "10.0.0.5", Port: 80},
	}}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, recorded.RefusedNodes)
	assert.Equal(t, 1, recorded.RefusedEdges)
	assert.Equal(t, []string{"host:10.0.0.5", "port:10.0.0.5:22/tcp"}, recorded.IDs)

	store.extraNodes, store.extraEdges = 0, 20000-1
	recorded, err = recorder.RecordAttackFacts(t.Context(), attack.Facts{Entities: []attack.Entity{
		{Kind: "port", Host: "10.0.0.5", Port: 22},
		{Kind: "port", Host: "10.0.0.5", Port: 81},
	}}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, 1, recorded.RefusedEdges)
	assert.Equal(t, 1, recorded.Edges)
}

func TestAttack_Record_NamesAStoredNodeThatIsNotThere(t *testing.T) {
	recorder := NewAttackRecorder(&attackStore{}, 4, &attackSignals{})

	recorded, err := recorder.RecordAttackFacts(t.Context(), attack.Facts{
		Entities: []attack.Entity{{Ref: "a", Kind: "access", Host: "db", Account: "root"}},
		Links:    []attack.Link{{From: "vulnerability:nope @ db", Relation: "yields_access", To: "a"}},
	}, nil, nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"relation yields_access: there is no node vulnerability:nope @ db"}, recorded.Rejected)
}

func TestAttack_Record_ReportsADatabaseFailure(t *testing.T) {
	failure := errors.New("down")

	_, err := NewAttackRecorder(&attackStore{chainErr: failure}, 4, &attackSignals{}).
		RecordAttackFacts(t.Context(), attackPort, nil, nil)

	assert.ErrorIs(t, err, failure)
}

func TestAttack_SyncFinding_FollowsAChangedTargetAndKeepsWhatWasLinked(t *testing.T) {
	store := &attackStore{}
	recorder := NewAttackRecorder(store, 4, &attackSignals{})
	finding := database.Finding{ID: 3, Title: "SQLi", Severity: "high", Status: "open", Target: "10.0.0.5"}
	require.NoError(t, recorder.SyncFinding(t.Context(), finding))
	_, err := recorder.RecordAttackFacts(t.Context(), attack.Facts{
		Entities: []attack.Entity{{Ref: "a", Kind: "access", Host: "10.0.0.5", Account: "db"}},
		Links:    []attack.Link{{From: "vulnerability:sqli @ 10.0.0.5", Relation: "yields_access", To: "a"}},
	}, nil, nil)
	require.NoError(t, err)

	finding.Target = "10.0.0.5:5432"
	require.NoError(t, recorder.SyncFinding(t.Context(), finding))

	chain := store.chainText()
	assert.Contains(t, chain, "vulnerability:sqli @ 10.0.0.5:5432/tcp -yields_access-> access:db@10.0.0.5")
	assert.Contains(t, chain, "port:10.0.0.5:5432/tcp -has_vulnerability-> vulnerability:sqli @ 10.0.0.5:5432/tcp")
	assert.NotContains(t, chain, "vulnerability:sqli @ 10.0.0.5")
	assert.NotContains(t, chain, "host:10.0.0.5 -has_vulnerability-> vulnerability:sqli @ 10.0.0.5:5432/tcp")

	// A target that another node already describes takes the finding over.
	_, err = recorder.RecordAttackFacts(t.Context(), attack.Facts{Entities: []attack.Entity{
		{Kind: "vulnerability", Name: "SQLi", Host: "10.0.0.6"},
	}}, nil, nil)
	require.NoError(t, err)
	finding.Target = "10.0.0.6"
	require.NoError(t, recorder.SyncFinding(t.Context(), finding))

	chain = store.chainText()
	assert.NotContains(t, chain, "vulnerability:sqli @ 10.0.0.5:5432/tcp")
	assert.Contains(t, chain, "vulnerability:sqli @ 10.0.0.6")
}

func TestAttack_PutMsg_ReadsScansOutOfOutputWithoutHoldingUpTheLog(t *testing.T) {
	store := &attackStore{}
	log := &terminalSink{}
	observed := ObserveTerminal(log, NewAttackRecorder(store, 4, &attackSignals{}))
	scan := "Nmap scan report for 10.0.0.9\r\n443/tcp open https\r\n"

	ctx, cancel := context.WithCancel(t.Context())
	for _, kind := range []database.TermlogType{database.TermlogTypeStdin, database.TermlogTypeStdout} {
		_, err := observed.PutMsg(ctx, kind, scan, 1, nil, nil)
		require.NoError(t, err)
	}
	cancel()

	assert.Equal(t, 2, log.messages)
	assert.Eventually(t, func() bool { return len(store.chainText()) == 5 }, 10*time.Second, 10*time.Millisecond)
	assert.Contains(t, store.chainText(), "service:10.0.0.9:443/tcp")
}

type terminalSink struct {
	tools.TermLogProvider
	messages int
}

func (s *terminalSink) PutMsg(context.Context, database.TermlogType, string, int64, *int64, *int64) (int64, error) {
	s.messages++
	return int64(s.messages), nil
}
