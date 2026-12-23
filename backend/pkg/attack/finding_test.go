package attack

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFinding_FromFinding_HangsTheWeaknessOnWhatItsTargetNames(t *testing.T) {
	for name, tc := range map[string]struct {
		target string
		from   string
		id     string
	}{
		"a url":             {"http://10.0.0.5/login?u=1", "endpoint:http://10.0.0.5/login", "vulnerability:sqli @ http://10.0.0.5/login"},
		"a site":            {"https://shop.example", "web_app:https://shop.example", "vulnerability:sqli @ https://shop.example"},
		"host and port":     {"10.0.0.5:22 (OpenSSH)", "port:10.0.0.5:22/tcp", "vulnerability:sqli @ 10.0.0.5:22/tcp"},
		"a bare address":    {"10.0.0.5", "host:10.0.0.5", "vulnerability:sqli @ 10.0.0.5"},
		"a path on a host":  {"shop.example/cart", "endpoint:http://shop.example/cart", "vulnerability:sqli @ http://shop.example/cart"},
		"another protocol":  {"ssh://root@10.0.0.5:2222", "port:10.0.0.5:2222/tcp", "vulnerability:sqli @ 10.0.0.5:2222/tcp"},
		"a component":       {"Login Form", "", "vulnerability:sqli @ login form"},
		"an impossible url": {"http:///admin", "", "vulnerability:sqli @ http:///admin"},
	} {
		t.Run(name, func(t *testing.T) {
			graph := FromFinding(Finding{ID: 7, Title: "SQLi", Severity: "high", Target: tc.target, Status: "open"})

			node := nodeByKey(graph, tc.id)
			if assert.NotNil(t, node.FindingID, keys(graph)) {
				assert.Equal(t, int64(7), *node.FindingID)
			}
			assert.Equal(t, "high", node.Properties["severity"])
			assert.Contains(t, node.Properties, "cve", "an empty rating field must clear the stored one")
			for _, edge := range graph.Edges {
				if edge.To.Kind == KindVulnerability {
					assert.Equal(t, tc.from, edge.From.String())
					assert.Equal(t, "finding", edge.Properties["origin"])
				}
			}
			assert.Equal(t, tc.from == "", len(graph.Edges) == 0)
		})
	}
}
