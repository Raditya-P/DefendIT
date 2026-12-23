package controller

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
)

const attackObserveTimeout = time.Minute

// Batches of one flow are stored one at a time, so that the bounds hold when agents write at once.
var attackLocks [64]sync.Mutex

// Terminal output is read beside the commands; this bounds how much of it is read at once.
var attackObservers = make(chan struct{}, 2)

// AttackRecorder writes the attack chain of one flow.
type AttackRecorder struct {
	db     database.Querier
	flowID int64
	pub    subscriptions.FlowPublisher
}

func NewAttackRecorder(db database.Querier, flowID int64, pub subscriptions.FlowPublisher) *AttackRecorder {
	return &AttackRecorder{db: db, flowID: flowID, pub: pub}
}

func (r *AttackRecorder) RecordAttackFacts(
	ctx context.Context,
	facts attack.Facts,
	taskID, subtaskID *int64,
) (attack.Recorded, error) {
	return r.Record(ctx, attack.Build(facts), taskID, subtaskID)
}

// Record stores a batch. What exceeds the bounds of the flow or names an unknown node is counted
// or listed in the result; an error means the database failed.
func (r *AttackRecorder) Record(
	ctx context.Context,
	graph attack.Graph,
	taskID, subtaskID *int64,
) (attack.Recorded, error) {
	lock := &attackLocks[uint64(r.flowID)%uint64(len(attackLocks))]
	lock.Lock()
	defer lock.Unlock()

	result := attack.Recorded{Rejected: graph.Rejected, Masked: graph.Masked}
	if len(graph.Nodes) == 0 && len(graph.Edges) == 0 {
		return result, nil
	}

	refs := make([]string, 0, len(graph.Nodes))
	for _, node := range graph.Nodes {
		refs = append(refs, node.String())
	}
	for _, edge := range graph.Edges {
		refs = append(refs, edge.From.String(), edge.To.String())
	}
	slices.Sort(refs)

	stored, err := r.db.GetAttackNodesByRefs(ctx, database.GetAttackNodesByRefsParams{
		FlowID: r.flowID, Refs: slices.Compact(refs),
	})
	if err != nil {
		return result, fmt.Errorf("failed to look up attack nodes: %w", err)
	}
	ids := make(map[attack.NodeID]int64, len(stored))
	for _, node := range stored {
		ids[attack.NodeID{Kind: attack.Kind(node.Kind), Key: node.Key}] = node.ID
	}
	count, err := r.db.CountFlowAttackChain(ctx, r.flowID)
	if err != nil {
		return result, fmt.Errorf("failed to count the attack chain: %w", err)
	}

	changed := false
	defer func() {
		if changed {
			r.pub.AttackChainChanged(ctx)
		}
	}()

	refused := map[attack.NodeID]bool{}
	for _, node := range graph.Nodes {
		if _, known := ids[node.NodeID]; !known {
			if count.Nodes >= attack.MaxNodes {
				refused[node.NodeID] = true
				result.RefusedNodes++
				continue
			}
			count.Nodes++
		}
		properties, err := json.Marshal(node.Properties)
		if err != nil {
			return result, fmt.Errorf("failed to encode properties: %w", err)
		}
		row, err := r.db.UpsertAttackNode(ctx, database.UpsertAttackNodeParams{
			Kind:       database.AttackNodeKind(node.Kind),
			Key:        database.SanitizeUTF8(node.Key),
			Label:      database.SanitizeUTF8(node.Label),
			Properties: properties,
			FindingID:  database.Int64ToNullInt64(node.FindingID),
			FlowID:     r.flowID,
			TaskID:     database.Int64ToNullInt64(taskID),
			SubtaskID:  database.Int64ToNullInt64(subtaskID),
		})
		if err != nil {
			return result, fmt.Errorf("failed to store an attack node: %w", err)
		}
		ids[node.NodeID] = row.ID
		changed = true
		result.IDs = append(result.IDs, node.String())
	}

	return r.recordEdges(ctx, graph.Edges, ids, refused, count.Edges, result, &changed)
}

type attackLink struct {
	from, to int64
	kind     database.AttackEdgeKind
}

func (r *AttackRecorder) recordEdges(
	ctx context.Context,
	edges []attack.Edge,
	ids map[attack.NodeID]int64,
	refused map[attack.NodeID]bool,
	total int64,
	result attack.Recorded,
	changed *bool,
) (attack.Recorded, error) {
	var froms []int64
	for _, edge := range edges {
		if id, ok := ids[edge.From]; ok {
			froms = append(froms, id)
		}
	}
	slices.Sort(froms)
	stored, err := r.db.GetAttackEdgesFrom(ctx, database.GetAttackEdgesFromParams{
		FlowID: r.flowID, FromIds: slices.Compact(froms),
	})
	if err != nil {
		return result, fmt.Errorf("failed to look up attack edges: %w", err)
	}
	known := make(map[attackLink]bool, len(stored))
	for _, edge := range stored {
		known[attackLink{edge.FromID, edge.ToID, edge.Kind}] = true
	}

	for _, edge := range edges {
		from, fromOK := ids[edge.From]
		to, toOK := ids[edge.To]
		if !fromOK || !toOK {
			missing := edge.From
			if fromOK {
				missing = edge.To
			}
			if refused[missing] {
				result.RefusedEdges++
			} else {
				result.Rejected = append(result.Rejected, fmt.Sprintf("relation %s: there is no node %s", edge.Relation, missing))
			}
			continue
		}
		link := attackLink{from, to, database.AttackEdgeKind(edge.Relation)}
		if !known[link] {
			if total >= attack.MaxEdges {
				result.RefusedEdges++
				continue
			}
			total++
		}
		properties := []byte("{}")
		if len(edge.Properties) > 0 {
			if properties, err = json.Marshal(edge.Properties); err != nil {
				return result, fmt.Errorf("failed to encode properties: %w", err)
			}
		}
		if _, err := r.db.UpsertAttackEdge(ctx, database.UpsertAttackEdgeParams{
			Kind: link.kind, Properties: properties, FromID: from, ToID: to, FlowID: r.flowID,
		}); err != nil {
			return result, fmt.Errorf("failed to store an attack edge: %w", err)
		}
		if !known[link] {
			known[link] = true
			*changed = true
		}
		result.Edges++
	}
	return result, nil
}

// SyncFinding makes the chain restate a finding as it is now stored.
func (r *AttackRecorder) SyncFinding(ctx context.Context, finding database.Finding) error {
	graph := attack.FromFinding(attack.Finding{
		ID: finding.ID, Title: finding.Title, Severity: string(finding.Severity), CVE: finding.Cve,
		CWE: finding.Cwe, Target: finding.Target, Status: string(finding.Status),
	})
	if err := r.move(ctx, finding.ID, graph); err != nil {
		return err
	}
	_, err := r.Record(ctx, graph, database.NullInt64ToInt64(finding.TaskID), database.NullInt64ToInt64(finding.SubtaskID))
	return err
}

// move renames the node of a finding whose title or target changed, so that it keeps what was
// linked to it, and drops the edge from its former target.
func (r *AttackRecorder) move(ctx context.Context, findingID int64, graph attack.Graph) error {
	current, err := r.db.GetFindingAttackNode(ctx, database.GetFindingAttackNodeParams{
		FlowID: r.flowID, FindingID: findingID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to get the node of a finding: %w", err)
	}

	i := slices.IndexFunc(graph.Nodes, func(n attack.Node) bool { return n.FindingID != nil })
	if i < 0 || graph.Nodes[i].Key == current.Key {
		return nil
	}
	next := graph.Nodes[i]

	taken, err := r.db.GetAttackNodesByRefs(ctx, database.GetAttackNodesByRefsParams{
		FlowID: r.flowID, Refs: []string{next.String()},
	})
	if err != nil {
		return fmt.Errorf("failed to look up attack nodes: %w", err)
	}
	if len(taken) > 0 {
		err = r.db.DeleteAttackNode(ctx, database.DeleteAttackNodeParams{ID: current.ID, FlowID: r.flowID})
	} else {
		if err = r.db.DeleteFindingAttackEdges(ctx, database.DeleteFindingAttackEdgesParams{
			FlowID: r.flowID, ToID: current.ID,
		}); err == nil {
			err = r.db.RenameAttackNode(ctx, database.RenameAttackNodeParams{
				Key: next.Key, Label: next.Label, ID: current.ID, FlowID: r.flowID,
			})
		}
	}
	if err != nil {
		return fmt.Errorf("failed to move the node of a finding: %w", err)
	}
	r.pub.AttackChainChanged(ctx)
	return nil
}

// SyncFindings brings every finding of the flow into the chain.
func (r *AttackRecorder) SyncFindings(ctx context.Context) error {
	findings, err := r.db.GetFlowFindings(ctx, r.flowID)
	if err != nil {
		return fmt.Errorf("failed to get flow findings: %w", err)
	}
	for _, finding := range findings {
		if err := r.SyncFinding(ctx, finding); err != nil {
			return err
		}
	}
	return nil
}

// ObserveOutput reads scan results out of the output of a command. It returns at once and only
// logs a failure: a command must not wait for this or fail with it.
func (r *AttackRecorder) ObserveOutput(ctx context.Context, output string, taskID, subtaskID *int64) {
	if !attack.HasScan(output) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, attackObserveTimeout)
		defer cancel()
		select {
		case attackObservers <- struct{}{}:
			defer func() { <-attackObservers }()
		case <-ctx.Done():
			return
		}
		if _, err := r.Record(ctx, attack.Build(attack.ParseScan(output)), taskID, subtaskID); err != nil {
			logrus.WithContext(ctx).WithError(err).WithField("flow_id", r.flowID).
				Warn("failed to store what a scan found")
		}
	}()
}

type observedTermLog struct {
	tools.TermLogProvider
	chain *AttackRecorder
}

// ObserveTerminal hands the output written to the terminal log to the attack chain.
func ObserveTerminal(log tools.TermLogProvider, chain *AttackRecorder) tools.TermLogProvider {
	return observedTermLog{TermLogProvider: log, chain: chain}
}

func (o observedTermLog) PutMsg(
	ctx context.Context,
	msgType database.TermlogType,
	msg string,
	containerID int64,
	taskID, subtaskID *int64,
) (int64, error) {
	if msgType == database.TermlogTypeStdout {
		o.chain.ObserveOutput(ctx, msg, taskID, subtaskID)
	}
	return o.TermLogProvider.PutMsg(ctx, msgType, msg, containerID, taskID, subtaskID)
}
