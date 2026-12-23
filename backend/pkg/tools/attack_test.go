package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"defendit/pkg/attack"
	"defendit/pkg/config"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeAttackProvider struct {
	facts             []attack.Facts
	taskID, subtaskID *int64
	recorded          attack.Recorded
	err               error
}

func (p *fakeAttackProvider) RecordAttackFacts(
	ctx context.Context, facts attack.Facts, taskID, subtaskID *int64,
) (attack.Recorded, error) {
	p.facts, p.taskID, p.subtaskID = append(p.facts, facts), taskID, subtaskID
	return p.recorded, errors.Join(p.err, ctx.Err())
}

type fakeAttackDB struct {
	database.Querier
	nodes  []database.AttackNode
	links  []database.GetAttackNodeLinksRow
	latest database.GetLatestAttackNodesParams
}

func (q *fakeAttackDB) CountAttackNodesByKind(ctx context.Context, _ int64) ([]database.CountAttackNodesByKindRow, error) {
	if len(q.nodes) == 0 {
		return nil, ctx.Err()
	}
	return []database.CountAttackNodesByKindRow{{Kind: "host", Total: int64(len(q.nodes))}}, ctx.Err()
}

func (q *fakeAttackDB) GetLatestAttackNodes(ctx context.Context, arg database.GetLatestAttackNodesParams) ([]database.AttackNode, error) {
	q.latest = arg
	return q.nodes, ctx.Err()
}

func (q *fakeAttackDB) SearchAttackNodes(ctx context.Context, arg database.SearchAttackNodesParams) ([]database.AttackNode, error) {
	if arg.Term == "nothing" {
		return nil, ctx.Err()
	}
	return q.nodes, ctx.Err()
}

func (q *fakeAttackDB) GetAttackNodeLinks(ctx context.Context, _ database.GetAttackNodeLinksParams) ([]database.GetAttackNodeLinksRow, error) {
	return q.links, ctx.Err()
}

func TestAttack_Handle_RecordsABatchAndSaysWhatWasLeftOut(t *testing.T) {
	task, subtask := int64(3), int64(4)
	provider := &fakeAttackProvider{recorded: attack.Recorded{
		IDs: []string{"host:a.b"}, Edges: 2, Masked: 1, RefusedNodes: 3, RefusedEdges: 1, Rejected: []string{"entity 2: no"},
	}}
	tool := NewAttackTool(1, &task, &subtask, &fakeAttackDB{}, provider)

	answer, err := tool.Handle(t.Context(), RecordAttackFactsToolName, json.RawMessage(
		`{"entities":[{"kind":"port","host":"a.b","port":"22"}],"relations":[{"from":"x","relation":"exposes","to":"y"}],"message":"m"}`))

	require.NoError(t, err)
	assert.Contains(t, answer, "recorded 1 entities and 2 relations. Ids for later relations: host:a.b")
	assert.Contains(t, answer, "REFUSED: the attack chain of this flow is full (limits: 5000 entities, 20000 relations). 3 new entities and 1 relations")
	assert.Contains(t, answer, "Secret values are never stored")
	assert.Contains(t, answer, "entity 2: no")
	require.Len(t, provider.facts, 1)
	assert.Equal(t, 22, provider.facts[0].Entities[0].Port)
	assert.Len(t, provider.facts[0].Links, 1)
	assert.Equal(t, &subtask, provider.subtaskID)
}

func TestAttack_Handle_AnswersBadArgumentsAndFailsOnlyOnStorage(t *testing.T) {
	provider := &fakeAttackProvider{}
	tool := NewAttackTool(1, nil, nil, &fakeAttackDB{}, provider)

	for args, want := range map[string]string{
		`{"entities":5}`:  "malformed",
		`{"message":"m"}`: "fill in entities or relations",
	} {
		answer, err := tool.Handle(t.Context(), RecordAttackFactsToolName, json.RawMessage(args))
		require.NoError(t, err)
		assert.Contains(t, answer, want)
	}
	assert.Empty(t, provider.facts)

	lost := errors.New("connection lost")
	provider.err = lost
	_, err := tool.Handle(t.Context(), RecordAttackFactsToolName, json.RawMessage(`{"entities":[{"kind":"host","host":"a.b"}]}`))
	require.ErrorIs(t, err, lost)
}

func TestAttack_Handle_SearchesTheChain(t *testing.T) {
	db := &fakeAttackDB{
		nodes: []database.AttackNode{
			{ID: 1, Kind: "host", Key: "10.0.0.5", Properties: []byte(`{"os":"linux","host":"10.0.0.5"}`)},
			{ID: 2, Kind: "host", Key: "10.0.0.6", Properties: []byte(`{}`)},
		},
		links: []database.GetAttackNodeLinksRow{
			{Kind: "has_port", FromKind: "host", FromKey: "10.0.0.5", ToKind: "port", ToKey: "10.0.0.5:22/tcp"},
		},
	}
	tool := NewAttackTool(1, nil, nil, db, &fakeAttackProvider{})
	search := func(args string) string {
		t.Helper()
		answer, err := tool.Handle(t.Context(), SearchAttackChainToolName, json.RawMessage(args))
		require.NoError(t, err)
		return answer
	}

	assert.Equal(t, "Stored: 2 host;\n- host:10.0.0.5 os=\"linux\"\n- host:10.0.0.6\n", search(`{"mode":"latest","limit":"9999"}`))
	assert.Equal(t, database.GetLatestAttackNodesParams{FlowID: 1, MaxRows: 200}, db.latest)
	search(`{"mode":"inventory","kind":"host"}`)
	assert.Equal(t, database.GetLatestAttackNodesParams{FlowID: 1, Kind: "host", MaxRows: 40}, db.latest)
	assert.Contains(t, search(`{"mode":"inventory","kind":"router"}`), "name the kind")
	linked := search(`{"mode":"linked","query":"10.0.0.5"}`)
	assert.Contains(t, linked, "host:10.0.0.5 -has_port-> port:10.0.0.5:22/tcp")
	assert.Contains(t, linked, "Also matching:\n- host:10.0.0.6")
	assert.Contains(t, search(`{"mode":"linked","query":"nothing"}`), `nothing matches "nothing"`)
	assert.Contains(t, search(`{"mode":"linked"}`), "give the entity")
	assert.Contains(t, search(`{"mode":"everything"}`), "mode must be")

	db.nodes = nil
	assert.Equal(t, "the attack chain of this flow is still empty", search(`{"mode":"latest"}`))
}

func TestAttack_NewAttackTool_IsOfferedToTheAgentsThatObserveTheTarget(t *testing.T) {
	handler := ExecutorHandler(func(context.Context, string, json.RawMessage) (string, error) { return "", nil })

	for name, tc := range map[string]struct {
		offered bool
		build   func(FlowToolsExecutor) (ContextToolsExecutor, error)
	}{
		"the primary agent": {true, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetPrimaryExecutor(PrimaryExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, Pentester: handler, Barrier: handler,
			})
		}},
		"the pentester": {true, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetPentesterExecutor(PentesterExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, HackResult: handler,
			})
		}},
		"the installer": {true, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetInstallerExecutor(InstallerExecutorConfig{
				Adviser: handler, Memorist: handler, Searcher: handler, MaintenanceResult: handler,
			})
		}},
		"the searcher": {true, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetSearcherExecutor(SearcherExecutorConfig{Memorist: handler, SearchResult: handler})
		}},
		"the assistant": {true, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetAssistantExecutor(AssistantExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, Pentester: handler,
			})
		}},
		"not the coder": {false, func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetCoderExecutor(CoderExecutorConfig{
				Adviser: handler, Installer: handler, Memorist: handler, Searcher: handler, CodeResult: handler,
			})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			db := &fakeContainerDB{row: toolsSandboxRow(database.ContainerStatusRunning, "primary")}
			executor, err := NewFlowToolsExecutor(db, &config.Config{}, &fakeDockerClient{}, nil, 1, 1)
			require.NoError(t, err)
			executor.SetAttackProvider(&fakeAttackProvider{})

			built, err := tc.build(executor)

			require.NoError(t, err)
			assert.Equal(t, tc.offered, built.IsFunctionExists("record_attack_facts"))
			assert.Equal(t, tc.offered, built.IsFunctionExists("search_attack_chain"))
		})
	}
}
