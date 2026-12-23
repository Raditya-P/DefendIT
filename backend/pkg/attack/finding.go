package attack

import (
	"net"
	"strconv"
	"strings"
)

// OriginFinding marks the edges a finding drew, which are redrawn when its target changes.
const (
	OriginProperty = "origin"
	OriginFinding  = "finding"
)

// Finding is what the chain restates of a recorded finding.
type Finding struct {
	ID                                        int64
	Title, Severity, CVE, CWE, Target, Status string
}

// FromFinding builds the vulnerability of a finding and whatever its target names. The node
// carries every rating field, empty ones included, so that a user's correction clears them.
func FromFinding(finding Finding) Graph {
	entity := Entity{Ref: "finding", Kind: string(KindVulnerability), Name: finding.Title}
	entity.URL, entity.Host, entity.Port, entity.Protocol = parseTarget(finding.Target)

	graph := Build(Facts{Entities: []Entity{entity}})
	if len(graph.Rejected) > 0 {
		// A target that only looks like an address must not cost the weakness itself.
		graph = Build(Facts{Entities: []Entity{{Kind: entity.Kind, Name: finding.Title}}})
	}

	for i := range graph.Nodes {
		node := &graph.Nodes[i]
		if node.Kind != KindVulnerability {
			continue
		}
		if len(graph.Edges) == 0 {
			node.Key = shorten(joinKey(node.Label, strings.ToLower(oneLine(Mask(finding.Target)))))
		}
		node.FindingID = &finding.ID
		node.Properties["severity"] = severity(finding.Severity)
		node.Properties["cve"] = strings.ToUpper(oneLine(Mask(finding.CVE)))
		node.Properties["cwe"] = strings.ToUpper(oneLine(Mask(finding.CWE)))
		node.Properties["status"] = finding.Status
		node.Properties["target"] = oneLine(Mask(finding.Target))
	}
	for i := range graph.Edges {
		if graph.Edges[i].To.Kind == KindVulnerability {
			graph.Edges[i].Properties = map[string]string{OriginProperty: OriginFinding}
		}
	}
	return graph
}

// parseTarget reads the forms agents write: a URL, host:port, a bare address or host name, each
// possibly followed by a remark. Anything else names a component, which has no node of its own.
func parseTarget(target string) (address, host string, port int, protocol string) {
	fields := strings.Fields(target)
	if len(fields) == 0 {
		return "", "", 0, ""
	}
	first := strings.TrimRight(fields[0], ",;")

	if scheme, rest, found := strings.Cut(first, "://"); found {
		switch strings.ToLower(scheme) {
		case "http", "https", "ws", "wss":
			return first, "", 0, ""
		}
		first, _, _ = strings.Cut(rest, "/")
		if at := strings.LastIndex(first, "@"); at >= 0 {
			first = first[at+1:]
		}
	}

	if name, number, err := net.SplitHostPort(first); err == nil {
		number, proto, _ := strings.Cut(number, "/")
		if value, err := strconv.Atoi(number); err == nil && value > 0 && value <= 65535 && looksLikeHost(name) {
			return "", name, value, proto
		}
		return "", "", 0, ""
	}

	name, path, hasPath := strings.Cut(first, "/")
	if !looksLikeHost(name) {
		return "", "", 0, ""
	}
	if hasPath && path != "" {
		return "http://" + first, "", 0, ""
	}
	return "", name, 0, ""
}

// looksLikeHost is stricter than NormalizeHost: a lone word of prose is a valid host name.
func looksLikeHost(name string) bool {
	normalized, ok := NormalizeHost(name)
	return ok && (normalized == "localhost" || strings.ContainsAny(normalized, ".:"))
}
