package attack

import (
	"cmp"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Coverage says which parts of the target have a finding or a recorded test and which were only
// seen. It measures the attack chain, so what nobody discovered is missing from it.
//
// A part is counted by itself only when it has nothing recorded below it or evidence of its own: a
// host with three open ports is three parts, and a fourth once a finding names the host. In doubt a
// part counts as untested, because a gap reported as tested goes unnoticed.
type Coverage struct {
	Findings int
	// Tested counts the parts with a recorded test and no finding.
	Tested int
	// Gaps are ordered by how much they matter, so that a reader may stop after any of them.
	Gaps []Gap
}

func (c Coverage) Parts() int { return c.Findings + c.Tested + len(c.Gaps) }

type Gap struct {
	Kind    Kind
	Address string
	Details string
	// Suspected names the weaknesses noted here that no finding confirms.
	Suspected string
	// Altered tells that a secret in the address was masked or its end cut off.
	Altered bool
}

type part struct {
	Gap
	host         string
	port         int
	open, closed bool
	found, tried bool
	covered      bool
}

// counts is false for a closed port, which is no gap, unless something was recorded about it.
func (p *part) counts() bool { return p.found || p.tried || p.open || !p.closed }

var (
	// An attempt named like one of these looked for things rather than tested one.
	discovery = regexp.MustCompile(`(?i)\b(nmap|masscan|rustscan|gobuster|ffuf|feroxbuster|dirb|dirbuster|dirsearch|httpx|` +
		`whatweb|wappalyzer|subfinder|amass|whois|traceroute|ping|discover\w*|enumerat\w*|recon\w*|fingerprint\w*|` +
		`banner\w*|crawl\w*|spider\w*|scan\w* (of )?(all )?ports|(dns|host|service) lookup|` +
		`(port|service|version|tcp|udp|syn|host|network|subnet|full|quick|initial|directory|content|path)[ -]?scan\w*|` +
		`(version|service|os|technology|software)[ -](check|detection|probe|identification)|` +
		`(directory|content|path|file|vhost|subdomain|dns)[ -](brute\w*|bust\w*|fuzz\w*|search))\b`)
	// An attempt that says one of these of itself never reached its target.
	undone = regexp.MustCompile(`(?i)\b(skipped|aborted|cancell?ed|planned|pending|unreachable|connection refused|timed? ?out|` +
		`(not|never) (yet )?(run|started|executed|attempted|performed|tested|reachable|installed|tried)|` +
		`(could|did) not (run|start|connect|reach)|no (route|connection))\b`)
)

func isTest(attempt Node) bool {
	if discovery.MatchString(attempt.Label) || undone.MatchString(attempt.Label) {
		return false
	}
	for _, value := range attempt.Properties {
		if undone.MatchString(value) {
			return false
		}
	}
	return true
}

// Cover measures the chain of a flow. Tested are the addresses CommandTargets returned for its commands.
func Cover(graph Graph, tested []string) Coverage {
	names := hostNames(graph.Nodes)
	nodes := make(map[NodeID]Node, len(graph.Nodes))
	parts := map[string]*part{}
	for _, node := range graph.Nodes {
		nodes[node.NodeID] = node
		if id := partID(node.NodeID, names); id != "" {
			if parts[id] == nil {
				parts[id] = &part{Gap: Gap{Kind: node.Kind, Address: id}}
			}
			parts[id].describe(node)
		}
	}

	attempted := map[NodeID]bool{}
	for _, edge := range graph.Edges {
		attempt, stored := nodes[edge.To]
		if edge.Relation == RelationTargetedBy && stored && isTest(attempt) {
			attempted[edge.From] = true
		}
	}
	for _, edge := range graph.Edges {
		on := parts[partID(edge.From, names)]
		if on == nil {
			continue
		}
		on.tried = on.tried || attempted[edge.From]
		if edge.Relation != RelationHasVulnerability && edge.Relation != RelationHasMisconfiguration {
			continue
		}
		weakness, stored := nodes[edge.To]
		switch {
		case !stored:
		case weakness.FindingID != nil && weakness.Properties["status"] != "false_positive":
			on.found = true
		case weakness.FindingID != nil || attempted[edge.To]:
			on.tried = true
		case on.Suspected == "":
			on.Suspected = weakness.Label
		default:
			on.Suspected += "; " + weakness.Label
		}
	}
	for _, address := range tested {
		for _, id := range nearest(address, names) {
			if parts[id] != nil {
				parts[id].tried = true
				break
			}
		}
	}
	for _, edge := range graph.Edges {
		switch edge.Relation {
		case RelationHasPort, RelationRunsService, RelationHostsApp, RelationHasEndpoint:
			above, below := parts[partID(edge.From, names)], parts[partID(edge.To, names)]
			if above != nil && below != nil && above != below && below.counts() {
				above.covered = true
			}
		}
	}

	return summarize(parts)
}

func summarize(parts map[string]*part) Coverage {
	var coverage Coverage
	var gaps []*part
	for _, p := range parts {
		switch {
		case p.found:
			coverage.Findings++
		case p.tried:
			coverage.Tested++
		case p.counts() && !p.covered:
			gaps = append(gaps, p)
		}
	}
	slices.SortFunc(gaps, func(a, b *part) int {
		return cmp.Or(
			cmp.Compare(min(len(b.Suspected), 1), min(len(a.Suspected), 1)),
			cmp.Compare(slices.Index(Kinds, a.Kind), slices.Index(Kinds, b.Kind)),
			compareHosts(a.host, b.host),
			cmp.Compare(a.port, b.port),
			strings.Compare(a.Address, b.Address),
		)
	})
	for _, p := range gaps {
		address := legible(p.Address)
		coverage.Gaps = append(coverage.Gaps, Gap{
			Kind: p.Kind, Address: address, Details: legible(p.Details), Suspected: legible(p.Suspected),
			Altered: address != p.Address,
		})
	}
	return coverage
}

func legible(text string) string { return truncate(oneLine(Mask(text)), maxLabelRunes) }

// describe adds what a node says. A port and its service are one part, and so are a site and its
// front page.
func (p *part) describe(node Node) {
	properties := node.Properties
	switch node.Kind {
	case KindHost:
		p.host, p.Details = p.Address, cmp.Or(properties["hostname"], p.Details)
	case KindPort:
		p.host, p.port, _, _ = splitPortKey(p.Address)
		switch properties["state"] {
		case "open":
			p.open = true
		case "closed", "filtered":
			p.closed = true
		}
	case KindService:
		p.Kind = KindService
		if host, port, _, ok := splitPortKey(p.Address); ok {
			p.host, p.port = host, port
		} else {
			p.host = properties["host"]
		}
		details := []string{properties["name"], strings.TrimSpace(properties["product"] + " " + properties["version"])}
		details = slices.DeleteFunc(details, func(detail string) bool { return detail == "" })
		p.Details = cmp.Or(strings.Join(details, ", "), p.Details)
	case KindWebApp, KindEndpoint:
		if node.Kind == KindWebApp {
			p.Kind = KindWebApp
		}
		// The key of a long address is cut; its property is not.
		if address := properties["url"]; address != "" {
			p.Address = strings.TrimSuffix(address, "/")
		}
		if at, ok := parseURL(p.Address); ok {
			p.host, p.port = at.host, at.port
		}
	}
}

// hostNames maps a name to the address a scan found it on, so that a test by name counts for the
// address too. A name seen on several addresses may be any of them and is left out.
func hostNames(nodes []Node) map[string]string {
	names := map[string]string{}
	for _, node := range nodes {
		name, ok := NormalizeHost(node.Properties["hostname"])
		if node.Kind != KindHost || !ok || !isAddress(node.Key) || isAddress(name) {
			continue
		}
		if known, seen := names[name]; seen && known != node.Key {
			names[name] = name
			continue
		}
		names[name] = node.Key
	}
	return names
}

func isAddress(host string) bool {
	_, err := netip.ParseAddr(host)
	return err == nil
}

// partID is empty for a node that is no part of the target, such as a credential.
func partID(id NodeID, names map[string]string) string {
	switch id.Kind {
	case KindHost:
		return machine(id.Key, names)
	case KindPort, KindService:
		if host, port, protocol, ok := splitPortKey(id.Key); ok {
			return portKey(machine(host, names), port, protocol)
		}
		return id.Key
	case KindWebApp, KindEndpoint:
		return strings.TrimSuffix(id.Key, "/")
	}
	return ""
}

func machine(host string, names map[string]string) string {
	if address, ok := names[host]; ok {
		return address
	}
	return host
}

// nearest lists the ids a tested address can have, from itself outwards: a test of a page nobody
// recorded still counts for its site.
func nearest(address string, names map[string]string) []string {
	if at, ok := parseURL(address); ok {
		host := machine(at.host, names)
		return []string{shorten(at.origin + at.path), at.origin, portKey(host, at.port, "tcp"), host}
	}
	if host, port, protocol, ok := splitPortKey(address); ok {
		host = machine(host, names)
		return []string{portKey(host, port, protocol), host}
	}
	return []string{machine(address, names)}
}

// splitPortKey reads the form written by portKey.
func splitPortKey(key string) (host string, port int, protocol string, ok bool) {
	at := strings.LastIndex(key, "/")
	if at < 0 {
		return "", 0, "", false
	}
	host, number, err := net.SplitHostPort(key[:at])
	if err != nil {
		return "", 0, "", false
	}
	port, err = strconv.Atoi(number)
	normalized, valid := NormalizeHost(host)
	return normalized, port, key[at+1:], err == nil && valid
}

func compareHosts(a, b string) int {
	left, leftErr := netip.ParseAddr(a)
	right, rightErr := netip.ParseAddr(b)
	if leftErr == nil && rightErr == nil {
		return left.Compare(right)
	}
	return strings.Compare(a, b)
}
