package report

import (
	"fmt"
	"strings"
	"testing"

	"defendit/pkg/attack"

	"github.com/stretchr/testify/assert"
)

// coverageText renders only the block, without its heading.
func coverageText(coverage *attack.Coverage, work ...Work) string {
	in := Input{Coverage: coverage, Work: work, Layout: Layout{Sections: []Section{generated(BlockCoverage)}}}
	_, text, _ := strings.Cut(Markdown(in), "## What Was Not Tested\n\n")
	return text
}

func TestCoverage_Markdown_CountsThePartsAndListsTheUntestedOnes(t *testing.T) {
	assert.Equal(t, `Hosts, ports, services and pages on record: 6, of which 3 with a finding, 1 with a recorded test but no finding, and 2 with no recorded test.

"No recorded test" does not mean safe or vulnerable: the record holds nothing that tested the item. Whatever was never discovered is not counted.

| Type | No recorded test | Details |
| --- | --- | --- |
| Endpoint | https://shop.example.com/cart\|new | Noted but not confirmed: Verbose errors |
| Web application | https://10.0.0.6 | nginx. Noted but not confirmed: Debug page |
`, coverageText(&attack.Coverage{Findings: 3, Tested: 1, Gaps: []attack.Gap{
		{Kind: attack.KindEndpoint, Address: "https://shop.example.com/cart|new", Suspected: "Verbose errors"},
		{Kind: attack.KindWebApp, Address: "https://10.0.0.6", Details: "nginx", Suspected: "Debug page"},
	}}))
}

func TestCoverage_Markdown_DoesNotClaimFullCoverageOfAnEmptyRecord(t *testing.T) {
	assert.Equal(t, "No hosts, ports, services or pages were recorded, so there is nothing to measure what was tested against.\n",
		coverageText(&attack.Coverage{}))
}

func TestCoverage_Markdown_HasNoTableWhenEveryPartWasTested(t *testing.T) {
	got := coverageText(&attack.Coverage{Findings: 1, Tested: 2})

	assert.Contains(t, got, "on record: 3, of which 1 with a finding, 2 with a recorded test but no finding, and 0 with no recorded test.")
	assert.Contains(t, got, "Whatever was never discovered is not counted.")
	assert.NotContains(t, got, "|")
}

func TestCoverage_Markdown_SaysHowManyRowsAreLeftOut(t *testing.T) {
	var gaps []attack.Gap
	var work []Work
	for i := range 53 {
		gaps = append(gaps, attack.Gap{Kind: attack.KindHost, Address: fmt.Sprintf("10.0.0.%d", i+1)})
		work = append(work, Work{Title: fmt.Sprintf("Step %d", i+1), Status: "created", Subtask: true})
	}

	table, steps, found := strings.Cut(coverageText(&attack.Coverage{Gaps: gaps}, work[:52]...), "Planned work that failed or was not finished:\n")

	assert.True(t, found)
	assert.Contains(t, table, "and 53 with no recorded test.")
	assert.Contains(t, table, "| Host | 10.0.0.50 |  |\n\nNot listed here: 3 more.\n")
	assert.Contains(t, steps, "| Step 50 | Created |\n\nNot listed here: 2 more.\n")
}

func TestCoverage_Markdown_ListsTheSubtasksThatDidNotFinish(t *testing.T) {
	work := []Work{
		{Title: "Test the shop", Status: "failed"},
		{Title: "Scan ports", Status: "finished", Subtask: true},
		{Title: "Try injections", Status: "failed", Subtask: true},
		{Title: "Collect evidence", Status: "created", Subtask: true},
	}

	assert.Equal(t, `Planned work that failed or was not finished:

| Activity | Status |
| --- | --- |
| Try injections | Failed |
| Collect evidence | Created |
`, coverageText(nil, work...), "what could not be measured is left out, the plan is not")
	assert.Empty(t, coverageText(nil, work[:2]...))
}
