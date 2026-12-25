package report

import (
	"time"

	"defendit/pkg/attack"
)

func scored(value float64) *float64 { return &value }

// engagement is a finished flow against one host: three findings recorded out of order, with
// the Markdown, pipes and control characters real tool output carries, and two parts nobody tested.
func engagement(template Template) Input {
	layout, _ := Shipped(template)
	return Input{
		Layout:    layout,
		Title:     "Assessment of shop.example.com",
		Client:    "Example Ltd",
		Language:  "English",
		CreatedAt: time.Date(2026, time.March, 5, 23, 30, 0, 0, time.UTC),
		Branding:  Branding{Company: "Acme Security", Footer: "Confidential", Accent: "#0F766E"},
		Findings: []Finding{
			{
				ID: 1, Title: "Directory listing on /static", Severity: SeverityLow, Target: "shop.example.com", Status: "open",
				Description: "The web server lists the directory.", Remediation: "Disable autoindex.",
			},
			{
				ID: 2, Title: "SQL injection in | search", Severity: SeverityCritical, Score: scored(9.8),
				Vector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", CWE: "CWE-89", Target: "https://shop.example.com/search", Status: "confirmed",
				Description:    "# Overview\nThe `q` parameter reaches the query.\n\n## Detail\nIt is not **escaped**.",
				ProofOfConcept: "$ curl 'https://shop.example.com/search?q=1%27'\n\x1b[31mSQL syntax error\x1b[0m\tnear <q>",
				Impact:         "Full read of the database.", Remediation: "Use bound parameters. Then review the other queries.",
			},
			{
				ID: 3, Title: "Outdated TLS", Severity: SeverityCritical, Score: scored(9.1), Target: "10.0.0.5:443", Status: "resolved",
				Description: "TLS 1.0 is offered.", Remediation: "Require TLS 1.2.",
			},
		},
		Work: []Work{
			{Title: "Test the shop", Status: "finished", Input: "Test shop.example.com", Result: "Done"},
			{Title: "Scan ports", Status: "finished", Result: "443 open", Subtask: true},
			{Title: "Try injections", Status: "failed", Result: "One hit", Subtask: true},
			{Title: "Write up", Status: "waiting"},
			{Title: "Collect evidence", Status: "created", Subtask: true},
		},
		Coverage: &attack.Coverage{Findings: 3, Tested: 1, Gaps: []attack.Gap{
			{Kind: attack.KindEndpoint, Address: "https://shop.example.com/cart|new", Suspected: "Verbose errors"},
			{Kind: attack.KindService, Address: "10.0.0.5:22/tcp", Details: "ssh, OpenSSH 9.2p1"},
		}},
		Narrative: map[string]string{
			"summary": "The shop has **one** serious problem.", "approach": "Only the shop was tested.",
			"recommendations": "1. Fix the search\n2. Patch TLS", "attack": "First a scan.", "risk": "Customer data.", "priorities": "- Fund the fix",
		},
	}
}
