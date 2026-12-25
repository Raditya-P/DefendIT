// Package compare tells what two flows recorded differently about a target. It knows only the
// records: what one flow lacks may be gone, or that flow never looked for it.
package compare

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"defendit/pkg/attack"
	"defendit/pkg/database"
)

// MaxListed bounds every list of a Result; the totals count what was cut off as well.
const MaxListed = 200

// Result sorts the records of two flows, T, by what became of them; C is how a changed one is told.
type Result[T, C any] struct {
	// New is only in the later flow, NotFound only in the earlier one.
	New      []T
	NotFound []T
	Changed  []C

	NewTotal       int
	NotFoundTotal  int
	ChangedTotal   int
	UnchangedTotal int
}

type (
	FindingResult = Result[database.Finding, FindingChange]
	NodeResult    = Result[database.AttackNode, NodeChange]
)

type FindingChange struct {
	Before, After database.Finding
}

type PropertyChange struct {
	Name, Before, After string
}

type NodeChange struct {
	Node       database.AttackNode
	Properties []PropertyChange
}

// findingKey restates the unique index of the findings of a flow.
type findingKey struct{ title, target string }

func keyOfFinding(finding database.Finding) findingKey {
	return findingKey{strings.ToLower(finding.Title), strings.ToLower(finding.Target)}
}

// Findings keeps the order it is given. A finding that no flow holds for real, because each flow
// that has it calls it a false positive, is left out; one that only one of them calls so has changed.
func Findings(earlier, later []database.Finding) FindingResult {
	reported := map[findingKey]bool{}
	for _, finding := range slices.Concat(earlier, later) {
		if finding.Status != database.FindingStatusFalsePositive {
			reported[keyOfFinding(finding)] = true
		}
	}
	dismissed := func(finding database.Finding) bool { return !reported[keyOfFinding(finding)] }

	return sortOut(
		slices.DeleteFunc(slices.Clone(earlier), dismissed),
		slices.DeleteFunc(slices.Clone(later), dismissed),
		keyOfFinding,
		func(before, after database.Finding) (FindingChange, bool) {
			return FindingChange{before, after}, before.Severity != after.Severity || before.Status != after.Status
		},
	)
}

var (
	// Findings cover the weaknesses; what else the chain holds tells how a flow went, not what the target is.
	comparedKinds = []attack.Kind{
		attack.KindHost, attack.KindPort, attack.KindService, attack.KindWebApp, attack.KindEndpoint,
	}
	comparedProperties = []string{"state", "name", "product", "version"}
)

type node struct {
	database.AttackNode
	properties map[string]string
}

// Nodes compares the hosts, ports, services, web apps and endpoints of two attack chains, and
// orders them by kind and key.
func Nodes(earlier, later []database.AttackNode) (NodeResult, error) {
	before, err := readNodes(earlier)
	if err != nil {
		return NodeResult{}, err
	}
	after, err := readNodes(later)
	if err != nil {
		return NodeResult{}, err
	}

	sorted := sortOut(before, after,
		func(n node) attack.NodeID { return attack.NodeID{Kind: attack.Kind(n.Kind), Key: n.Key} },
		func(before, after node) (NodeChange, bool) {
			changes := changedProperties(before.properties, after.properties)
			return NodeChange{after.AttackNode, changes}, len(changes) > 0
		},
	)
	return NodeResult{
		New:            stored(sorted.New),
		NotFound:       stored(sorted.NotFound),
		Changed:        sorted.Changed,
		NewTotal:       sorted.NewTotal,
		NotFoundTotal:  sorted.NotFoundTotal,
		ChangedTotal:   sorted.ChangedTotal,
		UnchangedTotal: sorted.UnchangedTotal,
	}, nil
}

func readNodes(rows []database.AttackNode) ([]node, error) {
	nodes := make([]node, 0, len(rows))
	for _, row := range rows {
		if !slices.Contains(comparedKinds, attack.Kind(row.Kind)) {
			continue
		}
		read := node{AttackNode: row}
		if err := json.Unmarshal(row.Properties, &read.properties); err != nil {
			return nil, fmt.Errorf("failed to read the properties of attack node %d: %w", row.ID, err)
		}
		nodes = append(nodes, read)
	}
	slices.SortFunc(nodes, func(a, b node) int {
		return cmp.Or(
			cmp.Compare(kindRank(a), kindRank(b)),
			cmp.Compare(a.Key, b.Key),
		)
	})
	return nodes, nil
}

func kindRank(n node) int { return slices.Index(comparedKinds, attack.Kind(n.Kind)) }

func stored(nodes []node) []database.AttackNode {
	rows := make([]database.AttackNode, 0, len(nodes))
	for _, n := range nodes {
		rows = append(rows, n.AttackNode)
	}
	return rows
}

// changedProperties skips a property that only one flow recorded: the other did not look at it,
// as a scan without version detection does. Agents and scanners differ in how they capitalize.
func changedProperties(before, after map[string]string) []PropertyChange {
	var changes []PropertyChange
	for _, name := range comparedProperties {
		was, is := before[name], after[name]
		if was != "" && is != "" && !strings.EqualFold(was, is) {
			changes = append(changes, PropertyChange{name, was, is})
		}
	}
	return changes
}

func sortOut[T, C any, K comparable](
	earlier, later []T,
	key func(T) K,
	change func(before, after T) (C, bool),
) Result[T, C] {
	result := Result[T, C]{New: []T{}, NotFound: []T{}, Changed: []C{}}

	before := make(map[K]T, len(earlier))
	for _, item := range earlier {
		before[key(item)] = item
	}
	seen := make(map[K]bool, len(later))
	for _, item := range later {
		seen[key(item)] = true
		was, known := before[key(item)]
		if !known {
			add(&result.New, &result.NewTotal, item)
			continue
		}
		if told, changed := change(was, item); changed {
			add(&result.Changed, &result.ChangedTotal, told)
			continue
		}
		result.UnchangedTotal++
	}
	for _, item := range earlier {
		if !seen[key(item)] {
			add(&result.NotFound, &result.NotFoundTotal, item)
		}
	}
	return result
}

func add[T any](list *[]T, total *int, item T) {
	*total++
	if len(*list) < MaxListed {
		*list = append(*list, item)
	}
}
