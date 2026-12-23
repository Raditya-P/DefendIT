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

type attackVersion struct {
	At         time.Time         `json:"at"`
	Label      string            `json:"label"`
	Properties map[string]string `json:"properties"`
}

func TestAttackChain_UpsertAttackNode_MergesKeepsHistoryAndGuardsFindings(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	flowID := seedFlow(t, db, seedUser(t, db), time.Now())
	finding, err := q.RecordFinding(t.Context(), database.RecordFindingParams{
		Title: "SQLi", Severity: "high", Source: database.FindingSourceAgent, FlowID: flowID,
	})
	require.NoError(t, err)

	upsert := func(label, properties string, findingID int64) database.AttackNode {
		t.Helper()
		node, err := q.UpsertAttackNode(t.Context(), database.UpsertAttackNodeParams{
			Kind: database.AttackNodeKindVulnerability, Key: "sqli", Label: label,
			Properties: json.RawMessage(properties), FlowID: flowID,
			FindingID: sql.NullInt64{Int64: findingID, Valid: findingID != 0},
		})
		require.NoError(t, err)
		return node
	}
	versions := func(node database.AttackNode) []attackVersion {
		t.Helper()
		var history []attackVersion
		require.NoError(t, json.Unmarshal(node.History, &history))
		return history
	}

	first := upsert("SQLi", `{"severity":"low","cve":"CVE-1"}`, 0)
	assert.True(t, first.FirstSeen.Equal(first.UpdatedAt))
	assert.Empty(t, versions(first))

	same := upsert("", `{"severity":"low"}`, 0)
	assert.Equal(t, first.ID, same.ID)
	assert.Equal(t, "SQLi", same.Label)
	assert.True(t, same.UpdatedAt.Equal(first.UpdatedAt), "the same fact again changes nothing")
	assert.Empty(t, versions(same))

	changed := upsert("", `{"severity":"medium","status":"open"}`, 0)
	assert.JSONEq(t, `{"severity":"medium","cve":"CVE-1","status":"open"}`, string(changed.Properties))
	assert.True(t, changed.UpdatedAt.After(first.UpdatedAt))
	history := versions(changed)
	require.Len(t, history, 1)
	assert.Equal(t, "low", history[0].Properties["severity"])
	assert.True(t, history[0].At.Equal(first.UpdatedAt))

	upsert("SQL injection", `{"severity":"critical","cve":""}`, finding.ID)
	observed := upsert("sql thing", `{"severity":"info","banner":"x"}`, 0)
	assert.Equal(t, "SQL injection", observed.Label, "a finding outranks what is observed")
	assert.JSONEq(t, `{"severity":"critical","cve":"","status":"open","banner":"x"}`, string(observed.Properties))
	assert.Equal(t, finding.ID, observed.FindingID.Int64)

	for i := range 30 {
		observed = upsert("", `{"n":"`+string(rune('a'+i%26))+`"}`, finding.ID)
	}
	history = versions(observed)
	assert.Len(t, history, 16)
	assert.Equal(t, "low", history[0].Properties["severity"], "the state it appeared in stays")

	_, err = q.DeleteFinding(t.Context(), database.DeleteFindingParams{ID: finding.ID, FlowID: flowID})
	require.NoError(t, err)
	nodes, err := q.GetFlowAttackNodes(t.Context(), flowID)
	require.NoError(t, err)
	assert.Empty(t, nodes, "the node goes with its finding")
}

func TestAttackChain_Queries_LinkSearchAndVanishWithTheFlow(t *testing.T) {
	db := openSchema(t)
	q := database.New(db)
	userID := seedUser(t, db)
	flowID, otherID := seedFlow(t, db, userID, time.Now()), seedFlow(t, db, userID, time.Now())
	node := func(flow int64, kind database.AttackNodeKind, key, label string) database.AttackNode {
		t.Helper()
		stored, err := q.UpsertAttackNode(t.Context(), database.UpsertAttackNodeParams{
			Kind: kind, Key: key, Label: label, Properties: json.RawMessage(`{}`), FlowID: flow,
		})
		require.NoError(t, err)
		return stored
	}
	host := node(flowID, database.AttackNodeKindHost, "10.0.0.5", "10.0.0.5")
	port := node(flowID, database.AttackNodeKindPort, "10.0.0.5:22/tcp", "22/tcp")
	node(otherID, database.AttackNodeKindHost, "10.0.0.5", "10.0.0.5")
	link := database.UpsertAttackEdgeParams{
		Kind: database.AttackEdgeKindHasPort, Properties: json.RawMessage(`{"origin":"finding"}`),
		FromID: host.ID, ToID: port.ID, FlowID: flowID,
	}
	first, err := q.UpsertAttackEdge(t.Context(), link)
	require.NoError(t, err)
	again, err := q.UpsertAttackEdge(t.Context(), link)
	require.NoError(t, err)
	assert.Equal(t, first.ID, again.ID)

	found, err := q.GetAttackNodesByRefs(t.Context(), database.GetAttackNodesByRefsParams{
		FlowID: flowID, Refs: []string{"port:10.0.0.5:22/tcp", "host:nope"},
	})
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, port.ID, found[0].ID)

	matches, err := q.SearchAttackNodes(t.Context(), database.SearchAttackNodesParams{FlowID: flowID, Term: "host:10.0.0.5", MaxRows: 5})
	require.NoError(t, err)
	require.NotEmpty(t, matches)
	assert.Equal(t, host.ID, matches[0].ID)
	matches, err = q.SearchAttackNodes(t.Context(), database.SearchAttackNodesParams{FlowID: flowID, Term: "22/TCP", MaxRows: 5})
	require.NoError(t, err)
	require.Len(t, matches, 1)

	links, err := q.GetAttackNodeLinks(t.Context(), database.GetAttackNodeLinksParams{FlowID: flowID, NodeID: port.ID, MaxRows: 5})
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, "10.0.0.5", links[0].FromKey)

	ports, err := q.GetLatestAttackNodes(t.Context(), database.GetLatestAttackNodesParams{FlowID: flowID, Kind: "port", MaxRows: 5})
	require.NoError(t, err)
	require.Len(t, ports, 1)
	all, err := q.GetLatestAttackNodes(t.Context(), database.GetLatestAttackNodesParams{FlowID: flowID, MaxRows: 5})
	require.NoError(t, err)
	assert.Len(t, all, 2)

	count, err := q.CountFlowAttackChain(t.Context(), flowID)
	require.NoError(t, err)
	assert.Equal(t, database.CountFlowAttackChainRow{Nodes: 2, Edges: 1}, count)

	require.NoError(t, q.RenameAttackNode(t.Context(), database.RenameAttackNodeParams{ID: port.ID, FlowID: flowID, Key: "x", Label: "y"}))
	require.NoError(t, q.DeleteFindingAttackEdges(t.Context(), database.DeleteFindingAttackEdgesParams{FlowID: flowID, ToID: port.ID}))
	edges, err := q.GetFlowAttackEdges(t.Context(), flowID)
	require.NoError(t, err)
	assert.Empty(t, edges)

	_, err = q.DeleteFlow(t.Context(), flowID)
	require.NoError(t, err)
	nodes, err := q.GetFlowAttackNodes(t.Context(), flowID)
	require.NoError(t, err)
	assert.Empty(t, nodes)
	others, err := q.GetFlowAttackNodes(t.Context(), otherID)
	require.NoError(t, err)
	assert.Len(t, others, 1)
}
