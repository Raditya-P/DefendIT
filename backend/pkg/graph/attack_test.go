package graph

import (
	"context"
	"testing"
	"time"

	"defendit/pkg/controller"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type graphAttackReader struct {
	controller.AttackReader
	read []int64
}

func (r *graphAttackReader) Read(ctx context.Context, flow database.Flow) error {
	r.read = append(r.read, flow.ID)
	return graphWrite(ctx, func() {})
}

func (r *graphAttackReader) State(int64) (bool, string) { return true, "one part failed" }

func attackResolver(db *reportsDB) (*Resolver, *graphAttackReader) {
	resolver, _ := reportsResolver(db)
	reader := &graphAttackReader{}
	resolver.AttackReader = reader
	return resolver, reader
}

func TestAttack_AttackChain_ReturnsNodesWithTheirHistoryAndTheStateOfAReading(t *testing.T) {
	since := time.Date(2026, 3, 5, 9, 0, 0, 0, time.UTC)
	db := &reportsDB{}
	db.attackNodes = []database.AttackNode{{
		ID: 1, Kind: "port", Key: "h:22/tcp", Label: "22/tcp", Properties: []byte(`{"state":"open"}`),
		History:   []byte(`[{"at":"2026-03-05T09:00:00.5+00:00","label":"22/tcp","properties":{"state":"closed"}}]`),
		FirstSeen: since, UpdatedAt: since.Add(time.Minute),
	}}
	db.attackEdges = []database.AttackEdge{{ID: 3, Kind: "has_port", FromID: 2, ToID: 1, FirstSeen: since}}
	resolver, _ := attackResolver(db)

	chain, err := resolver.Query().AttackChain(graphSessionContext("flows.view"), 5)

	require.NoError(t, err)
	require.Len(t, chain.Nodes, 1)
	assert.Equal(t, "open", chain.Nodes[0].Properties["state"])
	require.Len(t, chain.Nodes[0].History, 1)
	assert.Equal(t, "closed", chain.Nodes[0].History[0].Properties["state"])
	assert.True(t, chain.Nodes[0].History[0].At.Equal(since.Add(500*time.Millisecond)))
	require.Len(t, chain.Edges, 1)
	assert.Equal(t, int64(2), chain.Edges[0].Source)
	assert.True(t, chain.Reading)
	assert.Equal(t, "one part failed", chain.ReadError)
}

func TestAttack_ReadAttackChain_StartsAReadingAndTheChainStaysWithTheOwner(t *testing.T) {
	calls := map[string]func(*Resolver, context.Context) error{
		"attackChain": func(r *Resolver, ctx context.Context) error {
			_, err := r.Query().AttackChain(ctx, 5)
			return err
		},
		"readAttackChain": func(r *Resolver, ctx context.Context) error {
			_, err := r.Mutation().ReadAttackChain(ctx, 5)
			return err
		},
		"attackChainChanged": func(r *Resolver, ctx context.Context) error {
			_, err := r.Subscription().AttackChainChanged(ctx, 5)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			resolver, reader := attackResolver(&reportsDB{})
			stranger := SetUserType(graphUserContext(2, "flows.view", "flows.edit", "flows.subscribe"), "local")

			require.ErrorIs(t, call(resolver, stranger), ErrForbidden)
			require.Error(t, call(resolver, graphSessionContext()), "no privilege at all")
			assert.Empty(t, reader.read)

			ctx, cancel := context.WithCancel(graphSessionContext("flows.view", "flows.edit", "flows.subscribe"))
			defer cancel()
			require.NoError(t, call(resolver, ctx))
			if name == "readAttackChain" {
				assert.Equal(t, []int64{5}, reader.read)
			}
		})
	}
}

func TestAttack_UpdateFinding_RestatesItInTheChain(t *testing.T) {
	db := &reportsDB{}
	resolver, _ := attackResolver(db)
	input := validFinding()
	input.Target = "10.0.0.5"

	_, err := resolver.Mutation().UpdateFinding(graphSessionContext("flows.edit"), 5, 6, input)

	require.NoError(t, err)
	require.NotEmpty(t, db.attackNodes)
}

func TestAttack_DeleteFinding_KeepsWhatAnotherFindingStillSays(t *testing.T) {
	db := &reportsDB{}
	db.findings = []database.Finding{{ID: 9, FlowID: 5, Title: "XSS", Severity: "low", Target: "shop.example"}}
	resolver, _ := attackResolver(db)

	_, err := resolver.Mutation().DeleteFinding(graphSessionContext("flows.edit"), 5, 6)

	require.NoError(t, err)
	assert.NotEmpty(t, db.attackNodes)
}
