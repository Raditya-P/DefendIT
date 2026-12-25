package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"
)

func (r *Resolver) attackRecorder(userID, flowID int64) *controller.AttackRecorder {
	return controller.NewAttackRecorder(r.DB, flowID, r.Subscriptions.NewFlowPublisher(userID, flowID))
}

// syncAttackFinding follows a change a user made to a finding. The finding is already stored, so
// a failure is only logged; reading the results again repairs the chain.
func (r *Resolver) syncAttackFinding(ctx context.Context, userID int64, finding database.Finding) {
	if err := r.attackRecorder(userID, finding.FlowID).SyncFinding(ctx, finding); err != nil {
		r.Logger.WithError(err).Warnf("failed to update the attack chain for finding %d", finding.ID)
	}
}

// dropAttackFinding follows the deletion of a finding, whose node the database removes with it.
// Another finding of the same weakness puts it back.
func (r *Resolver) dropAttackFinding(ctx context.Context, userID, flowID int64) {
	recorder := r.attackRecorder(userID, flowID)
	if err := recorder.SyncFindings(ctx); err != nil {
		r.Logger.WithError(err).Warnf("failed to update the attack chain of flow %d", flowID)
	}
	r.Subscriptions.NewFlowPublisher(userID, flowID).AttackChainChanged(ctx)
}

func convertAttackChain(nodes []database.AttackNode, edges []database.AttackEdge) (*model.AttackChain, error) {
	converted, err := convertAttackNodes(nodes)
	if err != nil {
		return nil, err
	}
	chain := &model.AttackChain{Nodes: converted, Edges: make([]*model.AttackEdge, 0, len(edges))}
	for _, edge := range edges {
		chain.Edges = append(chain.Edges, &model.AttackEdge{
			ID:        edge.ID,
			Kind:      model.AttackEdgeKind(edge.Kind),
			Source:    edge.FromID,
			Target:    edge.ToID,
			FirstSeen: edge.FirstSeen,
		})
	}
	return chain, nil
}

func convertAttackNodes(nodes []database.AttackNode) ([]*model.AttackNode, error) {
	converted := make([]*model.AttackNode, 0, len(nodes))
	for _, node := range nodes {
		one, err := convertAttackNode(node)
		if err != nil {
			return nil, err
		}
		converted = append(converted, one)
	}
	return converted, nil
}

func convertAttackNode(node database.AttackNode) (*model.AttackNode, error) {
	converted := &model.AttackNode{
		ID:        node.ID,
		Kind:      model.AttackNodeKind(node.Kind),
		Key:       node.Key,
		Label:     node.Label,
		History:   []*model.AttackNodeVersion{},
		FindingID: database.NullInt64ToInt64(node.FindingID),
		TaskID:    database.NullInt64ToInt64(node.TaskID),
		SubtaskID: database.NullInt64ToInt64(node.SubtaskID),
		FirstSeen: node.FirstSeen,
		UpdatedAt: node.UpdatedAt,
	}
	if err := json.Unmarshal(node.Properties, &converted.Properties); err != nil {
		return nil, fmt.Errorf("failed to read the properties of attack node %d: %w", node.ID, err)
	}
	var history []struct {
		At         time.Time      `json:"at"`
		Label      string         `json:"label"`
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(node.History, &history); err != nil {
		return nil, fmt.Errorf("failed to read the history of attack node %d: %w", node.ID, err)
	}
	for _, version := range history {
		converted.History = append(converted.History, &model.AttackNodeVersion{
			At: version.At, Label: version.Label, Properties: version.Properties,
		})
	}
	return converted, nil
}
