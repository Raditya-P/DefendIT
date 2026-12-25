package report

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"defendit/pkg/attack"
	"defendit/pkg/kev"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func headings(markdown string) []string {
	var found []string
	open := ""
	lines := strings.Split(markdown, "\n")
	eachProse(lines, &open, func(i int) {
		if strings.HasPrefix(lines[i], "#") {
			found = append(found, lines[i])
		}
	})
	return found
}

func TestReport_Markdown_OrdersTheClientReportAndItsFindings(t *testing.T) {
	assert.Equal(t, []string{
		"# Assessment of shop.example.com",
		"## Executive Summary",
		"## Scope and Approach",
		"## Results at a Glance",
		"## Findings",
		"### 1. SQL injection in | search",
		"#### Description", "##### Overview", "###### Detail", "#### Impact", "#### Proof of Concept", "#### Remediation",
		"### 2. Outdated TLS",
		"#### Description", "#### Remediation",
		"### 3. Directory listing on /static",
		"#### Description", "#### Remediation",
		"## What Was Not Tested",
		"## Recommendations",
		"## Appendix A. Severity Scale",
		"## Appendix B. Work Performed",
	}, headings(Markdown(engagement(TemplateClient))))
}

func TestReport_Markdown_CountsAndListsEveryFinding(t *testing.T) {
	got := Markdown(engagement(TemplateClient))

	assert.Contains(t, got, "| Critical | High | Medium | Low | Informational | Total |\n| --- | --- | --- | --- | --- | --- |\n| 2 | 0 | 0 | 1 | 0 | 3 |")
	assert.Contains(t, got, `| 1 | SQL injection in \| search | Critical (9.8) | https://shop.example.com/search | Confirmed |`)
	assert.Contains(t, got, "| 2 | Outdated TLS | Critical (9.1) | 10.0.0.5:443 | Resolved |")
	assert.Contains(t, got, "| 3 | Directory listing on /static | Low | shop.example.com | Open |")
	assert.Contains(t, got, "| 1.2 | Try injections | Failed |\n| 2 | Write up | Waiting |\n| 2.1 | Collect evidence | Created |")
	assert.Contains(t, got, "**Prepared for:** Example Ltd  \n**Prepared by:** Acme Security  \n**Date:** 5 March 2026")
}

func TestReport_Markdown_SaysWhichFindingsAreKnownToBeExploited(t *testing.T) {
	in := engagement(TemplateClient)
	assert.NotContains(t, Markdown(in), "Known exploited")

	in.Findings[1].CVE = "CVE-2021-44228, CVE-2014-6271"
	in.Findings[1].KnownExploited = []kev.Entry{
		{CVE: "CVE-2021-44228", Added: "2021-12-10", Ransomware: true}, {CVE: "CVE-2014-6271", Added: "2022-01-28"},
	}
	got := Markdown(in)

	assert.Contains(t, got, "| CVE | CVE-2021-44228, CVE-2014-6271 |\n"+
		"| Known exploited | Yes: CVE-2021-44228 listed by CISA since 2021-12-10, used in ransomware attacks; CVE-2014-6271 listed by CISA since 2022-01-28 |\n")
	assert.Equal(t, 1, strings.Count(got, "Known exploited"))
}

func TestReport_Markdown_KeepsExploitationDetailOutOfTheLeadershipReport(t *testing.T) {
	got := Markdown(engagement(TemplateExecutive))

	assert.Equal(t, []string{
		"# Assessment of shop.example.com", "## Summary for Leadership", "## Business Risk", "## Priorities", "## Results at a Glance",
		"## What Was Not Tested",
	}, headings(got))
	assert.NotContains(t, got, "curl")
	assert.NotContains(t, got, "CVSS:3.1")
}

func TestReport_Markdown_PlansOnlyWhatIsStillOpenInTheTechnicalReport(t *testing.T) {
	_, plan, found := strings.Cut(Markdown(engagement(TemplateTechnical)), "## Remediation Plan\n\n")
	require.True(t, found)
	plan, _, _ = strings.Cut(plan, "\n\n")

	assert.Equal(t, "| Order | Finding | Severity | Action |\n| --- | --- | --- | --- |\n"+
		`| 1 | 1. SQL injection in \| search | Critical | Use bound parameters. |`+"\n"+
		"| 2 | 3. Directory listing on /static | Low | Disable autoindex. |", plan)
}

func TestReport_Markdown_SaysThatNothingWasFoundAndSkipsEmptyParts(t *testing.T) {
	in := engagement(TemplateClient)
	in.Findings, in.Work, in.Coverage, in.Narrative = nil, nil, nil, map[string]string{"summary": "  "}

	got := Markdown(in)

	assert.Contains(t, got, "No findings were recorded during this engagement.")
	assert.Equal(t, []string{"# Assessment of shop.example.com", "## Results at a Glance", "## Appendix A. Severity Scale"}, headings(got))
}

func TestReport_Markdown_ClosesAFenceAnAgentLeftOpen(t *testing.T) {
	in := engagement(TemplateClient)
	in.Findings = []Finding{{ID: 1, Title: "Leak", Severity: SeverityHigh, Description: "Seen:\n```http\nGET /\n# not a heading", Remediation: "Rotate the key."}}

	got := Markdown(in)

	assert.Contains(t, got, "# not a heading\n```\n\n#### Remediation")
	assert.Zero(t, len(regexp.MustCompile("(?m)^```").FindAllString(got, -1))%2)
	assert.Contains(t, headings(got), "## Appendix A. Severity Scale")
}

func TestReport_Sorted_PutsTheWorstFirstAndLeavesItsArgumentAlone(t *testing.T) {
	in := []Finding{
		{ID: 5, Severity: SeverityHigh}, {ID: 4, Severity: SeverityHigh, Score: scored(7.1)}, {ID: 3, Severity: SeverityHigh, Score: scored(8.8)},
		{ID: 2, Severity: SeverityInfo}, {ID: 1, Severity: SeverityHigh},
	}

	var order []int64
	for _, finding := range Sorted(in) {
		order = append(order, finding.ID)
	}

	assert.Equal(t, []int64{3, 4, 1, 5, 2}, order)
	assert.Equal(t, int64(5), in[0].ID)
}

// The files hold the whole documents, so that a change of any text or order shows in a diff.
func TestReport_Markdown_WritesTheShippedTemplatesWordForWord(t *testing.T) {
	for _, template := range []Template{TemplateClient, TemplateTechnical, TemplateExecutive} {
		bare := engagement(template)
		bare.Findings, bare.Work, bare.Narrative, bare.Client, bare.Branding = nil, nil, nil, "", Branding{}
		bare.Coverage = &attack.Coverage{}

		for file, in := range map[string]Input{string(template) + ".md": engagement(template), string(template) + "-empty.md": bare} {
			want, err := os.ReadFile("testdata/" + file)
			require.NoError(t, err)
			assert.Equal(t, string(want), Markdown(in), file)
		}
	}
}

// ownLayout uses every section type, a subsection, each block and both kinds of condition.
func ownLayout() Layout {
	return Layout{Cover: "{{title}} for {{client}} ({{findings.total}})", Sections: []Section{
		generated(BlockContents),
		{ID: "intro", Type: SectionText, Title: "About {{flow}}", Body: "# Why\n{{company}} tested on {{date}}: {{findings.critical}} critical, {{ findings.high }} high.",
			Sections: []Section{{ID: "sub", Type: SectionWritten, Title: "Context"}, {ID: "scale", Type: SectionGenerated, Block: BlockSeverityScale, Title: "Ratings"}}},
		{ID: "never", Type: SectionText, Title: "Only with findings of high", Body: "x", When: WhenSeverity, WhenSeverity: SeverityHigh},
		{ID: "each", Type: SectionRepeated, Title: "Fix Advice", Severity: SeverityCritical},
		generated(BlockFindingList),
		generated(BlockEvidence),
		{ID: "silent", Type: SectionWritten, Title: "Unwritten"},
	}}
}

func TestReport_Markdown_RendersEverySectionOfAnOwnTemplate(t *testing.T) {
	in := engagement(TemplateClient)
	in.Layout, in.Flow = ownLayout(), "Shop flow"
	in.Narrative = map[string]string{"sub": "## Inside\nText.", "each/2": "Bind it.", "each/3": "# Upgrade\nTLS.", "each/1": "not shown: below critical"}

	got := Markdown(in)

	assert.Equal(t, []string{
		"# Assessment of shop.example.com for Example Ltd (3)",
		"## Contents",
		"## About Shop flow", "### Why", "### Context", "#### Inside", "### Ratings",
		"## Only with findings of high",
		"## Fix Advice", "### 1. SQL injection in | search", "### 2. Outdated TLS", "#### Upgrade",
		"## All Findings",
		"## Appendix C. Evidence", "### 1. SQL injection in | search",
	}, headings(got))
	assert.Contains(t, got, "Acme Security tested on 5 March 2026: 2 critical, 0 high.")
	assert.Contains(t, got, "- About Shop flow\n  - Context\n  - Ratings\n- Only with findings of high\n- Fix Advice\n  - 1\\. SQL injection in | search\n")
	assert.NotContains(t, got, "not shown")
	assert.NotContains(t, got, "Unwritten")
	assert.Contains(t, got, `| 1 | SQL injection in \| search | Critical (9.8) | https://shop.example.com/search |  | Confirmed |`)
}

func TestReport_Markdown_LeavesOutSectionsWhoseConditionFails(t *testing.T) {
	in := engagement(TemplateClient)
	in.Findings = []Finding{{ID: 1, Title: "Banner", Severity: SeverityLow}}
	in.Layout = Layout{Sections: []Section{
		{ID: "a", Type: SectionText, Title: "With any", Body: "x", When: WhenFindings},
		{ID: "b", Type: SectionText, Title: "With medium", Body: "x", When: WhenSeverity, WhenSeverity: SeverityMedium},
		{ID: "c", Type: SectionText, Title: "With low", Body: "x", When: WhenSeverity, WhenSeverity: SeverityLow},
	}}

	assert.Equal(t, []string{"# Assessment of shop.example.com", "## With any", "## With low"}, headings(Markdown(in)))
	in.Findings = nil
	assert.Equal(t, []string{"# Assessment of shop.example.com"}, headings(Markdown(in)))
}
