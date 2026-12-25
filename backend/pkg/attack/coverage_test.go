package attack

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// gapLines writes the gaps as "kind address (details) !suspected".
func gapLines(coverage Coverage) []string {
	lines := []string{}
	for _, gap := range coverage.Gaps {
		line := string(gap.Kind) + " " + gap.Address
		if gap.Details != "" {
			line += " (" + gap.Details + ")"
		}
		if gap.Suspected != "" {
			line += " !" + gap.Suspected
		}
		lines = append(lines, line)
	}
	return lines
}

// chainOf joins what was observed with what was recorded as findings, as the store does.
func chainOf(facts Facts, findings ...Finding) Graph {
	graph := Build(facts)
	for _, finding := range findings {
		restated := FromFinding(finding)
		graph.Nodes = append(graph.Nodes, restated.Nodes...)
		graph.Edges = append(graph.Edges, restated.Edges...)
	}
	return graph
}

func TestCoverage_Cover_TellsATestFromASighting(t *testing.T) {
	ssh := Entity{Ref: "ssh", Kind: "service", Host: "10.0.0.5", Port: 22, Name: "ssh", Product: "OpenSSH", Version: "9.2p1", State: "open"}
	finding := Finding{ID: 1, Title: "Weak keys", Severity: "high", Target: "10.0.0.5:22", Status: "open"}
	refuted := finding
	refuted.Status = "false_positive"

	for name, tc := range map[string]struct {
		graph            Graph
		tested           []string
		findings, trials int
		gaps             []string
	}{
		"only seen": {
			graph: chainOf(Facts{Entities: []Entity{ssh}}),
			gaps:  []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1)"},
		},
		"a finding on the port": {
			graph: chainOf(Facts{Entities: []Entity{ssh}}, finding), findings: 1, gaps: []string{},
		},
		"a finding that was refuted": {
			graph: chainOf(Facts{Entities: []Entity{ssh}}, refuted), trials: 1, gaps: []string{},
		},
		"a weakness without a finding": {
			graph: chainOf(Facts{Entities: []Entity{ssh, {Kind: "vulnerability", Name: "CVE-2024-6387", Host: "10.0.0.5", Port: 22}}}),
			gaps:  []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1) !CVE-2024-6387"},
		},
		"an attempt against that weakness": {
			graph: chainOf(Facts{
				Entities: []Entity{ssh, {Ref: "v", Kind: "vulnerability", Name: "CVE-2024-6387", Host: "10.0.0.5", Port: 22}, {Ref: "a", Kind: "attempt", Name: "regreSSHion exploit"}},
				Links:    []Link{{From: "v", Relation: "targeted_by", To: "a"}},
			}), trials: 1, gaps: []string{},
		},
		"an attempt on the port": {
			graph:  chainOf(Facts{Entities: []Entity{ssh, {Kind: "attempt", Name: "password spraying", Host: "10.0.0.5", Port: 22}}}),
			trials: 1, gaps: []string{},
		},
		"an attempt that failed": {
			graph: chainOf(Facts{Entities: []Entity{ssh, {
				Kind: "attempt", Name: "password spraying", Host: "10.0.0.5", Port: 22, Properties: []Property{{Name: "outcome", Value: "failed"}},
			}}}),
			trials: 1, gaps: []string{},
		},
		"an attempt that never ran": {
			graph: chainOf(Facts{Entities: []Entity{ssh, {
				Kind: "attempt", Name: "password spraying", Host: "10.0.0.5", Port: 22, Properties: []Property{{Name: "outcome", Value: "Not executed, no word list"}},
			}}}),
			gaps: []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1)"},
		},
		"an attempt that only recognized software": {
			graph: chainOf(Facts{Entities: []Entity{ssh, {Kind: "attempt", Name: "SSH version check", Host: "10.0.0.5", Port: 22}}}),
			gaps:  []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1)"},
		},
		"an attempt that was a scan": {
			graph: chainOf(Facts{Entities: []Entity{ssh, {Kind: "attempt", Name: "Nmap version scan", Host: "10.0.0.5", Port: 22}}}),
			gaps:  []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1)"},
		},
		"a command that tested the port": {
			graph: chainOf(Facts{Entities: []Entity{ssh}}), tested: []string{"10.0.0.5:22/tcp"}, trials: 1, gaps: []string{},
		},
		"a command that tested another host": {
			graph: chainOf(Facts{Entities: []Entity{ssh}}), tested: []string{"10.0.0.6:22/tcp"},
			gaps: []string{"service 10.0.0.5:22/tcp (ssh, OpenSSH 9.2p1)"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := Cover(tc.graph, tc.tested)

			assert.Equal(t, tc.gaps, gapLines(got))
			assert.Equal(t, []int{tc.findings, tc.trials}, []int{got.Findings, got.Tested})
			assert.Equal(t, 1, got.Parts())
		})
	}
}

func TestCoverage_Cover_CountsAPartOnceAndNeverItsParents(t *testing.T) {
	graph := chainOf(Facts{Entities: []Entity{
		{Kind: "service", Host: "10.0.0.5", Port: 22, Name: "ssh"},
		{Kind: "endpoint", URL: "https://shop.example/"},
		{Kind: "endpoint", URL: "https://shop.example/cart"},
		{Kind: "endpoint", URL: "https://shop.example/search"},
		{Kind: "host", Host: "10.0.0.9"},
	}}, Finding{ID: 1, Title: "SQLi", Target: "https://shop.example/search?q=1", Status: "confirmed"})

	got := Cover(graph, nil)

	assert.Equal(t, []string{
		"host 10.0.0.9", "service 10.0.0.5:22/tcp (ssh)", "endpoint https://shop.example/cart",
	}, gapLines(got), "neither the site nor its front page, port or host is listed beside its pages")
	assert.Equal(t, 1, got.Findings)
	assert.Equal(t, 4, got.Parts())
}

func TestCoverage_Cover_KeepsAFindingOnTheParentApartFromItsParts(t *testing.T) {
	graph := chainOf(Facts{Entities: []Entity{
		{Kind: "endpoint", URL: "https://shop.example/cart"},
	}}, Finding{ID: 1, Title: "Old TLS", Target: "shop.example:443", Status: "open"})

	got := Cover(graph, nil)

	assert.Equal(t, []string{"endpoint https://shop.example/cart"}, gapLines(got))
	assert.Equal(t, 1, got.Findings)
}

func TestCoverage_Cover_LeavesOutPortsThatAreNotOpen(t *testing.T) {
	graph := chainOf(Facts{Entities: []Entity{
		{Kind: "port", Host: "10.0.0.5", Port: 23, State: "closed"},
		{Kind: "service", Host: "10.0.0.5", Port: 25, Name: "smtp", State: "filtered"},
		{Kind: "port", Host: "10.0.0.5", Port: 53, Protocol: "udp", State: "open|filtered"},
		{Kind: "port", Host: "10.0.0.6", Port: 23, State: "closed"},
	}})

	assert.Equal(t, []string{"host 10.0.0.6", "port 10.0.0.5:53/udp"}, gapLines(Cover(graph, nil)))
}

func TestCoverage_Cover_CountsATestForTheNearestPartItKnows(t *testing.T) {
	facts := Facts{Entities: []Entity{
		{Kind: "web_app", URL: "https://shop.example"},
		{Kind: "port", Host: "10.0.0.5", Port: 8080},
	}}

	for name, tc := range map[string]struct {
		tested string
		gaps   []string
	}{
		"a page nobody recorded":  {"https://shop.example/hidden", []string{"port 10.0.0.5:8080/tcp"}},
		"a site nobody recorded":  {"http://10.0.0.5:8080/login", []string{"web_app https://shop.example"}},
		"a port of a known host":  {"10.0.0.5:22/tcp", []string{"port 10.0.0.5:8080/tcp", "web_app https://shop.example"}},
		"a host nobody recorded":  {"10.0.0.7", []string{"port 10.0.0.5:8080/tcp", "web_app https://shop.example"}},
		"the same port, over udp": {"10.0.0.5:8080/udp", []string{"port 10.0.0.5:8080/tcp", "web_app https://shop.example"}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.gaps, gapLines(Cover(Build(facts), []string{tc.tested})))
		})
	}
}

func TestCoverage_Cover_KnowsAnAddressByTheNameAScanGaveIt(t *testing.T) {
	named := func(host string) Entity {
		return Entity{Kind: "host", Host: host, Properties: []Property{{Name: "hostname", Value: "shop.example"}}}
	}
	port := func(host string) Entity { return Entity{Kind: "service", Host: host, Port: 443, Name: "https"} }
	finding := Finding{ID: 1, Title: "Old TLS", Target: "shop.example:443", Status: "open"}

	one := Cover(chainOf(Facts{Entities: []Entity{named("10.0.0.5"), port("10.0.0.5")}}, finding), nil)
	two := Cover(chainOf(Facts{Entities: []Entity{named("10.0.0.5"), port("10.0.0.5"), named("10.0.0.6"), port("10.0.0.6")}}, finding), nil)

	assert.Empty(t, one.Gaps)
	assert.Equal(t, 1, one.Parts())
	assert.Equal(t, []string{"service 10.0.0.5:443/tcp (https)", "service 10.0.0.6:443/tcp (https)"}, gapLines(two),
		"a name on two addresses says nothing about which one was tested")
}

func TestCoverage_Cover_ListsWhatMattersFirst(t *testing.T) {
	graph := Build(Facts{Entities: []Entity{
		{Kind: "endpoint", URL: "http://10.0.0.10/a"},
		{Kind: "service", Host: "10.0.0.10", Port: 22, Name: "ssh"},
		{Kind: "service", Host: "10.0.0.9", Port: 443, Name: "https"},
		{Kind: "service", Host: "10.0.0.9", Port: 80, Name: "http"},
		{Kind: "misconfiguration", Name: "Directory listing", URL: "http://10.0.0.10/b"},
		{Kind: "misconfiguration", Name: "Debug page", URL: "http://10.0.0.10/b"},
	}})

	assert.Equal(t, []string{
		"endpoint http://10.0.0.10/b !Directory listing; Debug page",
		"service 10.0.0.9:80/tcp (http)", "service 10.0.0.9:443/tcp (https)", "service 10.0.0.10:22/tcp (ssh)",
		"endpoint http://10.0.0.10/a",
	}, gapLines(Cover(graph, nil)))
}

func TestCoverage_Cover_MasksSecretsAndBoundsTexts(t *testing.T) {
	id := NodeID{KindEndpoint, "http://a.example/reset"}
	graph := Graph{Nodes: []Node{
		{NodeID: id, Properties: map[string]string{"url": "http://a.example/reset/d41d8cd98f00b204e9800998ecf8427e"}},
		{NodeID: NodeID{KindMisconfiguration, "m"}, Label: "password=Hunter2! in the page " + strings.Repeat("x", 500)},
	}, Edges: []Edge{{From: id, To: NodeID{KindMisconfiguration, "m"}, Relation: RelationHasMisconfiguration}}}

	gaps := Cover(graph, nil).Gaps

	if assert.Len(t, gaps, 1) {
		assert.Equal(t, "http://a.example/reset/[redacted]", gaps[0].Address)
		assert.True(t, gaps[0].Altered)
		assert.Contains(t, gaps[0].Suspected, "password=[redacted] in the page")
		assert.Len(t, gaps[0].Suspected, 200)
	}
}

func TestCoverage_Cover_CountsATestOfAPageWhoseAddressHoldsASecret(t *testing.T) {
	const page = "http://a.example/reset/d41d8cd98f00b204e9800998ecf8427e"
	graph := Build(Facts{Entities: []Entity{{Kind: "endpoint", URL: page}, {Kind: "endpoint", URL: "http://a.example/login"}}})

	got := Cover(graph, CommandTargets("sqlmap -u "+page, "[exit code: 0]"))

	assert.Equal(t, []string{"endpoint http://a.example/login"}, gapLines(got))
	assert.False(t, got.Gaps[0].Altered)
	assert.Equal(t, 1, got.Tested)
}

func TestCoverage_Cover_HasNoPartsWithoutAChain(t *testing.T) {
	assert.Zero(t, Cover(Graph{}, []string{"10.0.0.5"}).Parts())
	assert.Zero(t, Cover(Build(Facts{Entities: []Entity{{Kind: "attempt", Name: "phishing"}}}), nil).Parts())
}

func TestCoverage_Cover_TakesTheScanOfAWholeNetworkAsSightings(t *testing.T) {
	var scan strings.Builder
	for i := range 3 {
		fmt.Fprintf(&scan, "Nmap scan report for 10.0.0.%d\n22/tcp open ssh OpenSSH 9.2p1\n23/tcp closed telnet\n", i+1)
	}

	got := Cover(Build(ParseScan(scan.String())), CommandTargets("nmap -sV --script vuln 10.0.0.1 10.0.0.2 10.0.0.3", scan.String()+"[exit code: 0]"))

	assert.Equal(t, []string{
		"service 10.0.0.1:22/tcp (ssh, OpenSSH 9.2p1)", "service 10.0.0.2:22/tcp (ssh, OpenSSH 9.2p1)",
		"service 10.0.0.3:22/tcp (ssh, OpenSSH 9.2p1)",
	}, gapLines(got))
}
