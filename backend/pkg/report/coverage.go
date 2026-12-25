package report

import (
	"fmt"
	"strings"

	"defendit/pkg/attack"
)

// maxCoverageRows bounds each table of what was not tested; a scan of a network finds thousands.
const maxCoverageRows = 50

var partNames = map[attack.Kind]string{
	attack.KindHost:     "Host",
	attack.KindPort:     "Port",
	attack.KindService:  "Service",
	attack.KindWebApp:   "Web application",
	attack.KindEndpoint: "Endpoint",
}

// Uses tells whether a report of this layout has the block.
func (l Layout) Uses(block Block) bool {
	for _, section := range l.flat() {
		if section.Type == SectionGenerated && section.Block == block {
			return true
		}
	}
	return false
}

func (in Input) listedGaps() []attack.Gap {
	if in.Coverage == nil {
		return nil
	}
	return in.Coverage.Gaps[:min(len(in.Coverage.Gaps), maxCoverageRows)]
}

func (d *document) coverage(in Input) {
	if in.Coverage != nil {
		d.gaps(*in.Coverage, in.listedGaps())
	}
	d.unfinished(in.Work)
}

func (d *document) gaps(coverage attack.Coverage, listed []attack.Gap) {
	if coverage.Parts() == 0 {
		d.paragraph(d.words.text("No hosts, ports, services or pages were recorded, so there is nothing to measure what was tested against."))
		return
	}
	d.paragraph(fmt.Sprintf(
		d.words.text("Hosts, ports, services and pages on record: %d, of which %d with a finding, %d with a recorded test but no finding, and %d with no recorded test."),
		coverage.Parts(), coverage.Findings, coverage.Tested, len(coverage.Gaps),
	))
	d.paragraph(d.words.text("\"No recorded test\" does not mean safe or vulnerable: the record holds nothing that tested the item. Whatever was never discovered is not counted."))
	if len(listed) == 0 {
		return
	}

	rows := make([][]string, 0, len(listed))
	for _, gap := range listed {
		details := gap.Details
		if gap.Suspected != "" {
			details = strings.TrimPrefix(details+". ", ". ") + fmt.Sprintf(d.words.text("Noted but not confirmed: %s"), gap.Suspected)
		}
		rows = append(rows, []string{d.words.text(partNames[gap.Kind]), gap.Address, details})
	}
	d.table(d.words.texts("Type", "No recorded test", "Details"), rows)
	d.left(len(coverage.Gaps) - len(listed))
}

func (d *document) unfinished(work []Work) {
	var rows [][]string
	for _, item := range work {
		if item.Subtask && item.Status != "finished" {
			rows = append(rows, []string{item.Title, d.words.text(humanStatus(item.Status))})
		}
	}
	if len(rows) == 0 {
		return
	}
	d.paragraph(d.words.text("Planned work that failed or was not finished:"))
	listed := rows[:min(len(rows), maxCoverageRows)]
	d.table(d.words.texts("Activity", "Status"), listed)
	d.left(len(rows) - len(listed))
}

func (d *document) left(count int) {
	if count > 0 {
		d.paragraph(fmt.Sprintf(d.words.text("Not listed here: %d more."), count))
	}
}
