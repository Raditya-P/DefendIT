package report

import (
	"slices"
	"testing"

	"defendit/pkg/attack"

	"github.com/stretchr/testify/assert"
)

func TestIdentifiers_Identifiers_FindsWhatAReaderWouldActOn(t *testing.T) {
	text := "Host 10.0.0.5 in 10.0.0.0/24 (fe80::1) serves https://Shop.example.com:8443/admin/login?x=1. " +
		"See CVE-2021-44228, mail Admin@Example.org, db.corp.internal, port 5432 and 53/udp, " +
		"hash d41d8cd98f00b204e9800998ecf8427e, again 10.0.0.5."

	var got []string
	for _, id := range Identifiers("Summary", text) {
		assert.Equal(t, "Summary", id.Place)
		got = append(got, id.Kind+" "+id.Value)
	}

	assert.Equal(t, []string{
		"domain shop.example.com", "port 8443", "path /admin/login",
		"email admin@example.org",
		"ip 10.0.0.5", "ip 10.0.0.0/24", "ip fe80::1",
		"cve CVE-2021-44228",
		"hash d41d8cd98f00b204e9800998ecf8427e",
		"port 5432", "port 53",
		"domain db.corp.internal",
	}, got)
}

func TestIdentifiers_Identifiers_LeavesOrdinaryProseAlone(t *testing.T) {
	assert.Empty(t, Identifiers("Summary", "Node.js 18.2.1 runs exploit.py and package.json, e.g. at 12:30:45 on 999.1.1.1; see README.md, node::10 and std::string and the co.uk registry."))
}

func TestIdentifiers_Input_ListsEachValueOnceWithItsFirstPlace(t *testing.T) {
	layout, _ := Shipped(TemplateClient)
	in := Input{
		Layout:    layout,
		Narrative: map[string]string{"summary": "10.0.0.5 is exposed", "recommendations": "Patch 10.0.0.5"},
		Findings:  []Finding{{Title: "Outdated TLS", Severity: SeverityLow, Target: "10.0.0.5", ProofOfConcept: "open 10.0.0.6"}},
	}

	assert.Equal(t, []Identifier{
		{Kind: "ip", Value: "10.0.0.5", Place: "Executive Summary"},
		{Kind: "ip", Value: "10.0.0.6", Place: "Outdated TLS"},
	}, in.Identifiers())
}

func TestIdentifiers_Input_ChecksTheListedPartsThatNobodyTested(t *testing.T) {
	in := Input{
		Layout: Layout{Sections: []Section{{ID: "gaps", Type: SectionGenerated, Block: BlockCoverage}}},
		Coverage: &attack.Coverage{Gaps: append([]attack.Gap{
			{Address: "10.0.0.1:22/tcp"}, {Address: "https://10.0.0.2/reset/[redacted]", Altered: true},
		}, slices.Repeat([]attack.Gap{{Address: "10.0.0.3"}}, 48)...)},
	}
	in.Coverage.Gaps = append(in.Coverage.Gaps, attack.Gap{Address: "10.0.0.4"})

	assert.Equal(t, []Identifier{
		{Kind: "ip", Value: "10.0.0.1", Place: "What Was Not Tested"},
		{Kind: "port", Value: "22", Place: "What Was Not Tested"},
		{Kind: "ip", Value: "10.0.0.3", Place: "What Was Not Tested"},
	}, in.Identifiers(), "neither an address that was masked nor one that is not listed")

	in.Layout.Sections[0].Block = BlockWork
	assert.Empty(t, in.Identifiers())
}

func TestIdentifiers_Input_ChecksEveryTextTheModelWroteForTheDocument(t *testing.T) {
	in := Input{
		Layout: Layout{Sections: []Section{
			{ID: "a", Type: SectionText, Title: "Fixed", Body: "10.1.1.1", Sections: []Section{{ID: "sub", Type: SectionWritten, Title: "Sub"}}},
			{ID: "off", Type: SectionWritten, Title: "Off", When: WhenSeverity, WhenSeverity: SeverityCritical},
			{ID: "each", Type: SectionRepeated, Title: "Advice", Severity: SeverityHigh},
		}},
		Narrative: map[string]string{"sub": "10.0.0.1", "off": "10.0.0.2", "each/1": "10.0.0.3", "each/2": "10.0.0.4"},
		Findings:  []Finding{{ID: 1, Title: "Hole", Severity: SeverityHigh}, {ID: 2, Title: "Minor", Severity: SeverityLow}},
	}

	assert.Equal(t, []Identifier{
		{Kind: "ip", Value: "10.0.0.1", Place: "Sub"},
		{Kind: "ip", Value: "10.0.0.3", Place: "Advice: Hole"},
	}, in.Identifiers())
}
