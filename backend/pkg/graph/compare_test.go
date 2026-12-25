package graph

import (
	"context"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// compareDB keeps the records of several flows apart; user 1 owns every flow but 9.
type compareDB struct {
	graphDB

	findingsOf map[int64][]database.Finding
	nodesOf    map[int64][]database.AttackNode
	read       []int64
}

func (db *compareDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if id == 9 {
		return database.Flow{ID: id, UserID: 2}, ctx.Err()
	}
	return database.Flow{ID: id, UserID: 1}, ctx.Err()
}

func (db *compareDB) GetFlowFindings(ctx context.Context, id int64) ([]database.Finding, error) {
	db.read = append(db.read, id)
	return db.findingsOf[id], ctx.Err()
}

func (db *compareDB) GetFlowAttackNodes(ctx context.Context, id int64) ([]database.AttackNode, error) {
	db.read = append(db.read, id)
	return db.nodesOf[id], ctx.Err()
}

func compareResolver(db *compareDB) *Resolver {
	resolver := graphResolver(&db.graphDB)
	resolver.DB = db
	return resolver
}

func TestCompare_FlowComparison_TellsTheLaterFlowFromTheEarlierOne(t *testing.T) {
	node := func(id int64, kind, key, properties string) database.AttackNode {
		return database.AttackNode{
			ID: id, Kind: database.AttackNodeKind(kind), Key: key, Properties: []byte(properties), History: []byte(`[]`),
		}
	}
	db := &compareDB{
		findingsOf: map[int64][]database.Finding{
			3: {
				{ID: 1, FlowID: 3, Title: "XSS", Severity: "high", Status: "open"},
				{ID: 2, FlowID: 3, Title: "SSRF", Severity: "high", Status: "open"},
				{ID: 3, FlowID: 3, Title: "Listing", Severity: "low", Status: "open"},
			},
			5: {
				{ID: 11, FlowID: 5, Title: "XSS", Severity: "low", Status: "open"},
				{ID: 12, FlowID: 5, Title: "SQL injection", Severity: "critical", Status: "open"},
				{ID: 13, FlowID: 5, Title: "Listing", Severity: "low", Status: "open"},
			},
		},
		nodesOf: map[int64][]database.AttackNode{
			3: {
				node(1, "host", "10.0.0.5", `{}`), node(2, "host", "10.0.0.6", `{}`),
				node(3, "port", "10.0.0.5:22/tcp", `{"state":"open"}`),
			},
			5: {
				node(11, "host", "10.0.0.5", `{}`), node(12, "host", "10.0.0.7", `{}`),
				node(13, "port", "10.0.0.5:22/tcp", `{"state":"closed"}`),
			},
		},
	}

	got, err := compareResolver(db).Query().FlowComparison(graphUserContext(1, "flows.view"), 5, 3)

	require.NoError(t, err)
	require.Len(t, got.Findings.New, 1)
	assert.Equal(t, int64(12), got.Findings.New[0].ID)
	require.Len(t, got.Findings.NotFound, 1)
	assert.Equal(t, int64(2), got.Findings.NotFound[0].ID)
	require.Len(t, got.Findings.Changed, 1)
	assert.Equal(t, "high", string(got.Findings.Changed[0].Before.Severity))
	assert.Equal(t, "low", string(got.Findings.Changed[0].After.Severity))
	assert.Equal(t, []int{1, 1, 1, 1}, []int{
		got.Findings.NewTotal, got.Findings.NotFoundTotal, got.Findings.ChangedTotal, got.Findings.UnchangedTotal,
	})

	require.Len(t, got.AttackNodes.New, 1)
	assert.Equal(t, "10.0.0.7", got.AttackNodes.New[0].Key)
	require.Len(t, got.AttackNodes.NotFound, 1)
	assert.Equal(t, "10.0.0.6", got.AttackNodes.NotFound[0].Key)
	require.Len(t, got.AttackNodes.Changed, 1)
	assert.Equal(t, int64(13), got.AttackNodes.Changed[0].Node.ID)
	require.Len(t, got.AttackNodes.Changed[0].Properties, 1)
	property := got.AttackNodes.Changed[0].Properties[0]
	assert.Equal(t, []string{"state", "open", "closed"}, []string{property.Name, property.Before, property.After})
	assert.Equal(t, []int{1, 1, 1, 1}, []int{
		got.AttackNodes.NewTotal, got.AttackNodes.NotFoundTotal, got.AttackNodes.ChangedTotal, got.AttackNodes.UnchangedTotal,
	})
}

func TestCompare_FlowComparison_ReadsNothingItMayNotShow(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx             context.Context
		flowID, earlier int64
		forbidden       bool
		says            string
	}{
		"the later flow of another user":   {graphUserContext(1, "flows.view"), 9, 3, true, "another user"},
		"the earlier flow of another user": {graphUserContext(1, "flows.view"), 5, 9, true, "another user"},
		"no privilege to view flows":       {graphUserContext(1, "flows.edit"), 5, 3, true, "flows.view"},
		"a flow with itself":               {graphUserContext(1, "flows.view"), 5, 5, false, "with itself"},
	} {
		t.Run(name, func(t *testing.T) {
			db := &compareDB{}

			_, err := compareResolver(db).Query().FlowComparison(tc.ctx, tc.flowID, tc.earlier)

			require.ErrorContains(t, err, tc.says)
			if tc.forbidden {
				require.ErrorIs(t, err, ErrForbidden)
			}
			assert.Empty(t, db.read)
		})
	}
}

func TestCompare_FlowComparison_LetsAnAdministratorCompareTheFlowsOfOthers(t *testing.T) {
	db := &compareDB{findingsOf: map[int64][]database.Finding{9: {{ID: 1, Title: "XSS", Severity: "high", Status: "open"}}}}

	got, err := compareResolver(db).Query().FlowComparison(graphUserContext(1, "flows.admin"), 9, 3)

	require.NoError(t, err)
	assert.Equal(t, 1, got.Findings.NewTotal)
}
