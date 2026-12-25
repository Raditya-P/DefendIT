package graph

import (
	"context"
	"fmt"

	"defendit/pkg/compare"
	"defendit/pkg/database/converter"
	"defendit/pkg/graph/model"
)

// compareFlows leaves it to the caller to check that the user may see both flows.
func (r *Resolver) compareFlows(ctx context.Context, earlierID, laterID int64) (*model.FlowComparison, error) {
	earlierFindings, err := r.DB.GetFlowFindings(ctx, earlierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the findings of flow %d: %w", earlierID, err)
	}
	laterFindings, err := r.DB.GetFlowFindings(ctx, laterID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the findings of flow %d: %w", laterID, err)
	}
	earlierNodes, err := r.DB.GetFlowAttackNodes(ctx, earlierID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the attack chain of flow %d: %w", earlierID, err)
	}
	laterNodes, err := r.DB.GetFlowAttackNodes(ctx, laterID)
	if err != nil {
		return nil, fmt.Errorf("failed to get the attack chain of flow %d: %w", laterID, err)
	}

	findings := compare.Findings(earlierFindings, laterFindings)
	nodes, err := compare.Nodes(earlierNodes, laterNodes)
	if err != nil {
		return nil, err
	}
	attackNodes, err := convertNodeComparison(nodes)
	if err != nil {
		return nil, err
	}
	return &model.FlowComparison{Findings: convertFindingComparison(findings), AttackNodes: attackNodes}, nil
}

func convertFindingComparison(findings compare.FindingResult) *model.FindingComparison {
	changed := make([]*model.FindingChange, 0, len(findings.Changed))
	for _, change := range findings.Changed {
		changed = append(changed, &model.FindingChange{
			Before: converter.ConvertFinding(change.Before),
			After:  converter.ConvertFinding(change.After),
		})
	}
	return &model.FindingComparison{
		New:            converter.ConvertFindings(findings.New),
		NotFound:       converter.ConvertFindings(findings.NotFound),
		Changed:        changed,
		NewTotal:       findings.NewTotal,
		NotFoundTotal:  findings.NotFoundTotal,
		ChangedTotal:   findings.ChangedTotal,
		UnchangedTotal: findings.UnchangedTotal,
	}
}

func convertNodeComparison(nodes compare.NodeResult) (*model.AttackNodeComparison, error) {
	appeared, err := convertAttackNodes(nodes.New)
	if err != nil {
		return nil, err
	}
	notFound, err := convertAttackNodes(nodes.NotFound)
	if err != nil {
		return nil, err
	}
	changed := make([]*model.AttackNodeChange, 0, len(nodes.Changed))
	for _, change := range nodes.Changed {
		node, err := convertAttackNode(change.Node)
		if err != nil {
			return nil, err
		}
		properties := make([]*model.AttackPropertyChange, 0, len(change.Properties))
		for _, property := range change.Properties {
			properties = append(properties, &model.AttackPropertyChange{
				Name: property.Name, Before: property.Before, After: property.After,
			})
		}
		changed = append(changed, &model.AttackNodeChange{Node: node, Properties: properties})
	}
	return &model.AttackNodeComparison{
		New:            appeared,
		NotFound:       notFound,
		Changed:        changed,
		NewTotal:       nodes.NewTotal,
		NotFoundTotal:  nodes.NotFoundTotal,
		ChangedTotal:   nodes.ChangedTotal,
		UnchangedTotal: nodes.UnchangedTotal,
	}, nil
}
