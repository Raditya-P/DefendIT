package attack

import (
	"fmt"
	"slices"
)

func keys(graph Graph) []string {
	list := make([]string, 0, len(graph.Nodes))
	for _, node := range graph.Nodes {
		list = append(list, node.String())
	}
	slices.Sort(list)
	return list
}

func links(graph Graph) []string {
	list := make([]string, 0, len(graph.Edges))
	for _, edge := range graph.Edges {
		list = append(list, fmt.Sprintf("%s -%s-> %s", edge.From, edge.Relation, edge.To))
	}
	slices.Sort(list)
	return list
}

func nodeByKey(graph Graph, id string) Node {
	for _, node := range graph.Nodes {
		if node.String() == id {
			return node
		}
	}
	return Node{}
}
