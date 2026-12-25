// Package report turns the findings and the work of a flow into a document. Tables, ratings
// and finding chapters are assembled in code from stored records; a model writes only the
// narrative sections between them, so it cannot alter a number, a rating or an address.
package report

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/kev"
)

type Finding struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	Severity       Severity `json:"severity"`
	Score          *float64 `json:"cvss_score,omitempty"`
	Vector         string   `json:"cvss_vector,omitempty"`
	CVE            string   `json:"cve,omitempty"`
	CWE            string   `json:"cwe,omitempty"`
	Target         string   `json:"target"`
	Description    string   `json:"description"`
	ProofOfConcept string   `json:"proof_of_concept"`
	Impact         string   `json:"impact"`
	Remediation    string   `json:"remediation"`
	Status         string   `json:"status"`
	// KnownExploited holds what CISA's catalog says about the CVE ids of the finding. Empty means
	// that none is listed, not that none is exploited.
	KnownExploited []kev.Entry `json:"known_exploited,omitempty"`
}

// Work is one task or subtask of the flow, in the order it ran.
type Work struct {
	Title   string
	Status  string
	Input   string
	Result  string
	Subtask bool
}

type Branding struct {
	Company string
	Accent  string
	Footer  string
	Logo    []byte
}

// Input is everything a report is made of. Narrative holds what the model wrote, keyed by the
// ID of the section, and for a repeated section by ID and finding, joined with a slash.
type Input struct {
	Layout    Layout
	Title     string
	Flow      string
	Client    string
	Language  string
	CreatedAt time.Time
	Findings  []Finding
	Work      []Work
	Narrative map[string]string
	Branding  Branding
	// Coverage is nil when it could not be measured.
	Coverage *attack.Coverage
}

// Sorted returns the findings worst first; equal ratings keep the higher score, then the older record.
func Sorted(findings []Finding) []Finding {
	sorted := slices.Clone(findings)
	slices.SortStableFunc(sorted, func(a, b Finding) int {
		if a.Severity != b.Severity {
			return a.Severity.rank() - b.Severity.rank()
		}
		left, right := score(a), score(b)
		switch {
		case left > right:
			return -1
		case left < right:
			return 1
		default:
			return int(a.ID - b.ID)
		}
	})
	return sorted
}

func score(f Finding) float64 {
	if f.Score == nil {
		return -1
	}
	return *f.Score
}

// Markdown renders the document. It is the one form every export is derived from.
func Markdown(in Input) string {
	findings := Sorted(in.Findings)
	// The table of contents names headings that may follow it, so the first pass only collects them.
	words := lexiconOf(in.Language)
	first := &document{words: words}
	first.render(in, findings)
	d := &document{contents: first.headings, words: words}
	d.render(in, findings)

	return strings.TrimSpace(d.String()) + "\n"
}

func (d *document) render(in Input, findings []Finding) {
	values := in.variables(findings)
	title := in.Title
	if in.Layout.Cover != "" {
		title = expand(in.Layout.Cover, values)
	}
	d.WriteString("# " + OneLine(title) + "\n\n")
	if in.Client != "" {
		d.line("**" + d.words.text("Prepared for:") + "** " + OneLine(in.Client) + "  ")
	}
	if in.Branding.Company != "" {
		d.line("**" + d.words.text("Prepared by:") + "** " + OneLine(in.Branding.Company) + "  ")
	}
	d.paragraph("**" + d.words.text("Date:") + "** " + in.date())

	for _, section := range in.Layout.Sections {
		d.section(section, 2, in, findings, values)
	}
}

func (in Input) date() string { return lexiconOf(in.Language).date(in.CreatedAt) }

func (in Input) variables(findings []Finding) map[string]string {
	language := in.Language
	if language == "" {
		language = "English"
	}
	values := map[string]string{
		"company": OneLine(in.Branding.Company), "client": OneLine(in.Client), "flow": OneLine(in.Flow),
		"title": OneLine(in.Title), "date": in.date(), "language": OneLine(language),
		"findings.total": strconv.Itoa(len(findings)),
	}
	counts := countBySeverity(findings)
	for _, severity := range severityOrder {
		values["findings."+string(severity)] = strconv.Itoa(counts[severity])
	}
	return values
}

func countBySeverity(findings []Finding) map[Severity]int {
	counts := make(map[Severity]int, len(severityOrder))
	for _, finding := range findings {
		counts[finding.Severity]++
	}
	return counts
}

func (s Section) applies(findings []Finding) bool {
	switch s.When {
	case WhenFindings:
		return len(findings) > 0
	case WhenSeverity:
		return slices.ContainsFunc(findings, func(f Finding) bool { return f.Severity.rank() <= s.WhenSeverity.rank() })
	default:
		return true
	}
}

// section writes one section and its subsections. A heading with nothing under it is left out.
func (d *document) section(s Section, level int, in Input, findings []Finding, values map[string]string) {
	if !s.applies(findings) {
		return
	}
	title := expand(s.Title, values)
	if title == "" {
		title = blockTitles[s.Block]
	}
	title = d.words.text(title)

	own := &document{contents: d.contents, words: d.words}
	switch s.Type {
	case SectionWritten:
		if text := strings.TrimSpace(in.Narrative[s.ID]); text != "" {
			own.paragraph(nest(text, level+1))
		}
	case SectionText:
		if text := strings.TrimSpace(expand(s.Body, values)); text != "" {
			own.paragraph(nest(text, level+1))
		}
	case SectionRepeated:
		for i, finding := range findings {
			text := strings.TrimSpace(in.Narrative[repeatedKey(s, finding)])
			if finding.Severity.rank() > s.Severity.rank() || text == "" {
				continue
			}
			own.heading(level+1, fmt.Sprintf("%d. %s", i+1, finding.Title))
			own.paragraph(nest(text, level+2))
		}
	case SectionGenerated:
		own.block(s.Block, level, in, findings)
	}
	for _, sub := range s.Sections {
		own.section(sub, level+1, in, findings, values)
	}

	if own.Len() == 0 {
		return
	}
	if s.Block != BlockContents {
		d.note(level, title)
	}
	d.paragraph(strings.Repeat("#", level) + " " + OneLine(title))
	d.WriteString(own.String())
	d.headings = append(d.headings, own.headings...)
}

func repeatedKey(s Section, f Finding) string { return s.ID + "/" + strconv.FormatInt(f.ID, 10) }

// block writes the body of a generated section; its heading is written by section.
func (d *document) block(block Block, level int, in Input, findings []Finding) {
	switch block {
	case BlockContents:
		d.index()
	case BlockOverview:
		d.overview(findings)
	case BlockFindingList:
		d.findingList(findings)
	case BlockFindings:
		d.chapters(findings, level)
	case BlockRemediationPlan:
		d.plan(findings)
	case BlockSeverityScale:
		d.scale()
	case BlockWork:
		d.work(in.Work)
	case BlockEvidence:
		d.evidence(findings, level)
	case BlockCoverage:
		d.coverage(in)
	}
}

var orderedMarker = regexp.MustCompile(`^(\d+)([.)])`)

// index lists the headings of the document as a nested list, two levels deep.
func (d *document) index() {
	for _, h := range d.contents {
		if h.level > 3 {
			continue
		}
		title := orderedMarker.ReplaceAllString(h.title, `$1\$2`)
		if strings.ContainsAny(title[:min(1, len(title))], "-+*#>") {
			title = `\` + title
		}
		d.line(strings.Repeat("  ", max(h.level-2, 0)) + "- " + title)
	}
	if d.Len() > 0 {
		d.line("")
	}
}

type document struct {
	strings.Builder
	headings []tocEntry
	contents []tocEntry
	words    lexicon
}

type tocEntry struct {
	level int
	title string
}

func (d *document) line(text string)      { d.WriteString(text + "\n") }
func (d *document) paragraph(text string) { d.WriteString(text + "\n\n") }

// note records a heading for the table of contents.
func (d *document) note(level int, title string) {
	if title = OneLine(title); title != "" {
		d.headings = append(d.headings, tocEntry{level, title})
	}
}

func (d *document) heading(level int, text string) {
	d.note(level, text)
	d.paragraph(strings.Repeat("#", min(level, 6)) + " " + OneLine(text))
}

func (d *document) table(header []string, rows [][]string) {
	d.line("| " + strings.Join(header, " | ") + " |")
	d.line("|" + strings.Repeat(" --- |", len(header)))
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, value := range row {
			cells[i] = cell(value)
		}
		d.line("| " + strings.Join(cells, " | ") + " |")
	}
	d.line("")
}

func (d *document) overview(findings []Finding) {
	if len(findings) == 0 {
		d.paragraph(d.words.text("No findings were recorded during this engagement."))
		return
	}

	counts := countBySeverity(findings)
	header, row := []string{}, []string{}
	for _, severity := range severityOrder {
		header = append(header, d.words.text(severity.title()))
		row = append(row, fmt.Sprint(counts[severity]))
	}
	d.table(append(header, "Total"), [][]string{append(row, fmt.Sprint(len(findings)))})

	rows := make([][]string, 0, len(findings))
	for i, finding := range findings {
		rows = append(rows, []string{fmt.Sprint(i + 1), finding.Title, finding.rating(d.words), finding.Target, d.words.text(humanStatus(finding.Status))})
	}
	d.table(d.words.texts("#", "Finding", "Severity", "Affected", "Status"), rows)
}

func (d *document) findingList(findings []Finding) {
	if len(findings) == 0 {
		return
	}
	rows := make([][]string, 0, len(findings))
	for i, f := range findings {
		rows = append(rows, []string{fmt.Sprint(i + 1), f.Title, f.rating(d.words), f.Target, f.CVE, d.words.text(humanStatus(f.Status))})
	}
	d.table(d.words.texts("#", "Finding", "Severity", "Affected", "CVE", "Status"), rows)
}

func (d *document) evidence(findings []Finding, level int) {
	for i, finding := range findings {
		if text := strings.TrimSpace(finding.ProofOfConcept); text != "" {
			d.heading(level+1, fmt.Sprintf("%d. %s", i+1, finding.Title))
			d.paragraph(nest(fenced(finding.ProofOfConcept), level+2))
		}
	}
}

func (f Finding) rating(words lexicon) string {
	if f.Score == nil {
		return words.text(f.Severity.title())
	}
	return fmt.Sprintf("%s (%.1f)", words.text(f.Severity.title()), *f.Score)
}

func (f Finding) exploitation(words lexicon) string {
	if len(f.KnownExploited) == 0 {
		return ""
	}
	listed := make([]string, len(f.KnownExploited))
	for i, entry := range f.KnownExploited {
		listed[i] = fmt.Sprintf(words.text("%s listed by CISA since %s"), entry.CVE, entry.Added)
		if entry.Ransomware {
			listed[i] += ", " + words.text("used in ransomware attacks")
		}
	}
	return words.text("Yes") + ": " + strings.Join(listed, "; ")
}

func (d *document) chapters(findings []Finding, level int) {
	for i, finding := range findings {
		d.heading(level+1, fmt.Sprintf("%d. %s", i+1, finding.Title))

		facts := [][]string{{d.words.text("Severity"), finding.rating(d.words)}, {d.words.text("Affected"), finding.Target}, {d.words.text("Status"), d.words.text(humanStatus(finding.Status))}}
		for _, fact := range [][]string{{d.words.text("CVSS vector"), finding.Vector}, {"CVE", finding.CVE}, {d.words.text("Known exploited"), finding.exploitation(d.words)}, {"CWE", finding.CWE}} {
			if fact[1] != "" {
				facts = append(facts, fact)
			}
		}
		d.table(d.words.texts("Property", "Value"), facts)

		d.part(level+2, d.words.text("Description"), finding.Description)
		d.part(level+2, d.words.text("Impact"), finding.Impact)
		d.part(level+2, d.words.text("Proof of Concept"), fenced(finding.ProofOfConcept))
		d.part(level+2, d.words.text("Remediation"), finding.Remediation)
	}
}

func (d *document) part(level int, title, text string) {
	if text = strings.TrimSpace(text); text == "" {
		return
	}
	d.heading(level, title)
	d.paragraph(nest(text, level+1))
}

func (d *document) plan(findings []Finding) {
	rows := [][]string{}
	for i, finding := range findings {
		if finding.Remediation == "" || finding.Status == "resolved" {
			continue
		}
		rows = append(rows, []string{fmt.Sprint(len(rows) + 1), fmt.Sprintf("%d. %s", i+1, finding.Title), d.words.text(finding.Severity.title()), firstSentence(finding.Remediation)})
	}
	if len(rows) == 0 {
		return
	}
	d.table(d.words.texts("Order", "Finding", "Severity", "Action"), rows)
}

func (d *document) scale() {
	d.table(d.words.texts("Severity", "CVSS 3.1 score", "Meaning"), [][]string{
		d.words.texts("Critical", "9.0 - 10.0", "Exploitable now with severe consequences. Fix immediately."),
		d.words.texts("High", "7.0 - 8.9", "Exploitable with serious consequences. Fix as a priority."),
		d.words.texts("Medium", "4.0 - 6.9", "Exploitable under conditions, or with limited consequences. Schedule a fix."),
		d.words.texts("Low", "0.1 - 3.9", "Hard to exploit or of little consequence. Fix when convenient."),
		d.words.texts("Informational", "0.0", "No direct risk. Worth knowing."),
	})
}

func (d *document) work(work []Work) {
	if len(work) == 0 {
		return
	}
	rows := make([][]string, 0, len(work))
	task, subtask := 0, 0
	for _, item := range work {
		number := ""
		if item.Subtask {
			subtask++
			number = fmt.Sprintf("%d.%d", task, subtask)
		} else {
			task++
			subtask = 0
			number = fmt.Sprint(task)
		}
		rows = append(rows, []string{number, item.Title, d.words.text(humanStatus(item.Status))})
	}
	d.table(d.words.texts("#", "Activity", "Status"), rows)
}

func humanStatus(status string) string {
	status = strings.ReplaceAll(status, "_", " ")
	if status == "" {
		return ""
	}
	return strings.ToUpper(status[:1]) + status[1:]
}

var spaces = regexp.MustCompile(`\s+`)

// Terminal output carries these; without the escape byte, which no document can hold, the
// rest of the sequence would be printed as text.
var ansiSequence = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|[@-Z\\\\^_])")

// OneLine drops terminal escape sequences and joins the lines of text into one.
func OneLine(text string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(ansiSequence.ReplaceAllString(text, ""), " "))
}

func cell(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(OneLine(text), `\|`, `|`), "|", `\|`)
}

var (
	atxHeading  = regexp.MustCompile(`^ {0,3}(#{1,6})(\s+.*)$`)
	fenceMarker = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	fenceRun    = regexp.MustCompile("`{3,}")
)

// nest pushes the headings of embedded text below its own section, so an agent's "# Result"
// cannot open a new chapter, and closes a code fence left open, which would swallow the rest.
func nest(text string, top int) string {
	text = ansiSequence.ReplaceAllString(text, "")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	open, highest := "", 6
	eachProse(lines, &open, func(i int) {
		if m := atxHeading.FindStringSubmatch(lines[i]); m != nil {
			highest = min(highest, len(m[1]))
		}
	})
	unclosed := open

	open = ""
	eachProse(lines, &open, func(i int) {
		if m := atxHeading.FindStringSubmatch(lines[i]); m != nil {
			lines[i] = strings.Repeat("#", min(max(len(m[1])-highest+top, top), 6)) + m[2]
		}
	})
	if unclosed != "" {
		lines = append(lines, unclosed)
	}
	return strings.Join(lines, "\n")
}

func eachProse(lines []string, open *string, visit func(int)) {
	for i, line := range lines {
		marker := fenceMarker.FindStringSubmatch(line)
		switch {
		case *open == "" && marker != nil:
			*open = marker[1]
		case *open == "":
			visit(i)
		case marker != nil && marker[1][0] == (*open)[0] && len(marker[1]) >= len(*open) && strings.TrimSpace(line) == marker[1]:
			*open = ""
		}
	}
}

func fenced(text string) string {
	text = strings.Trim(text, "\n")
	if strings.TrimSpace(text) == "" || fenceRun.MatchString(text) {
		return text
	}
	return "```\n" + text + "\n```"
}

func firstSentence(text string) string {
	text = OneLine(text)
	if end := strings.Index(text, ". "); end > 0 {
		return text[:end+1]
	}
	return text
}
