package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Template string

const (
	// TemplateClient is the full deliverable of an engagement.
	TemplateClient Template = "client"
	// TemplateTechnical is for the engineers who fix and retest.
	TemplateTechnical Template = "technical"
	// TemplateExecutive is for a board: no exploitation detail.
	TemplateExecutive Template = "executive"
	// TemplateCustom marks a report made from a layout of the user.
	TemplateCustom Template = "custom"
)

func (t Template) Valid() bool {
	_, ok := Shipped(t)
	return ok
}

type SectionType string

const (
	// SectionWritten is a narrative a model writes from the prompt of the section.
	SectionWritten SectionType = "written"
	// SectionText is Markdown of the user's own with variables.
	SectionText SectionType = "text"
	// SectionGenerated is a block assembled from stored records.
	SectionGenerated SectionType = "generated"
	// SectionRepeated is a narrative a model writes once for each finding of Severity or higher.
	SectionRepeated SectionType = "repeated"
)

type Block string

const (
	BlockContents        Block = "contents"
	BlockOverview        Block = "overview"
	BlockFindingList     Block = "finding_list"
	BlockFindings        Block = "findings"
	BlockRemediationPlan Block = "remediation_plan"
	BlockSeverityScale   Block = "severity_scale"
	BlockWork            Block = "work"
	BlockEvidence        Block = "evidence"
	BlockCoverage        Block = "coverage"
)

var blockTitles = map[Block]string{
	BlockContents:        "Contents",
	BlockOverview:        "Results at a Glance",
	BlockFindingList:     "All Findings",
	BlockFindings:        "Findings",
	BlockRemediationPlan: "Remediation Plan",
	BlockSeverityScale:   "Appendix A. Severity Scale",
	BlockWork:            "Appendix B. Work Performed",
	BlockEvidence:        "Appendix C. Evidence",
	BlockCoverage:        "What Was Not Tested",
}

// Data is a part of the engagement record a written section is shown.
type Data string

const (
	DataFindings   Data = "findings"
	DataResults    Data = "results"
	DataScope      Data = "scope"
	DataStatistics Data = "statistics"
)

var allData = []Data{DataFindings, DataResults, DataScope, DataStatistics}

type Condition string

const (
	WhenAlways   Condition = "always"
	WhenFindings Condition = "findings"
	WhenSeverity Condition = "severity"
)

// Section is one part of a layout. Its ID keys the narrative a report stores, so it never
// changes once a report has been made from the layout.
type Section struct {
	ID     string      `json:"id"`
	Type   SectionType `json:"type"`
	Title  string      `json:"title,omitempty"`
	Prompt string      `json:"prompt,omitempty"`
	Words  int         `json:"words,omitempty"`
	Shows  []Data      `json:"shows,omitempty"`
	Body   string      `json:"body,omitempty"`
	Block  Block       `json:"block,omitempty"`
	// Severity is the lowest rating a repeated section runs for.
	Severity     Severity  `json:"severity,omitempty"`
	When         Condition `json:"when,omitempty"`
	WhenSeverity Severity  `json:"when_severity,omitempty"`
	// Sections are one level deep, under a written or fixed text section.
	Sections []Section `json:"sections,omitempty"`
}

// Layout is what a report is made after. Accent and Footer, when set, replace those of the branding.
type Layout struct {
	// Cover is the title line of the document; empty means the title of the report.
	Cover    string    `json:"cover,omitempty"`
	Accent   string    `json:"accent,omitempty"`
	Footer   string    `json:"footer,omitempty"`
	Sections []Section `json:"sections"`
}

// ShippedName is the name a shipped template is listed under.
func ShippedName(t Template) (name, description string) {
	switch t {
	case TemplateClient:
		return "Client report", "Summary, scope, every finding in detail and a plan for fixing them."
	case TemplateTechnical:
		return "Technical report", "How the attack went, every finding in detail and the work behind it, for engineers."
	case TemplateExecutive:
		return "Executive summary", "The risk and the priorities in plain language, without technical detail."
	default:
		return "", ""
	}
}

// StoredLayout is the layout of a stored report: its own copy, or without one that of its
// shipped template.
func StoredLayout(t Template, data []byte) (Layout, error) {
	if len(data) == 0 {
		layout, ok := Shipped(t)
		if !ok {
			return Layout{}, fmt.Errorf("unknown report template %q", t)
		}
		return layout, nil
	}
	var layout Layout
	if err := json.Unmarshal(data, &layout); err != nil {
		return Layout{}, fmt.Errorf("failed to read the layout of the report: %w", err)
	}
	return layout, nil
}

// Brand returns the branding with what the layout overrides.
func (l Layout) Brand(branding Branding) Branding {
	if l.Accent != "" {
		branding.Accent = l.Accent
	}
	if l.Footer != "" {
		branding.Footer = l.Footer
	}
	return branding
}

func narrative(id, title string, words int, prompt string) Section {
	return Section{ID: id, Type: SectionWritten, Title: title, Words: words, Prompt: prompt, Shows: slices.Clone(allData)}
}

func generated(block Block) Section {
	return Section{ID: strings.ReplaceAll(string(block), "_", "-"), Type: SectionGenerated, Block: block}
}

// Shipped returns a fresh copy of one of the layouts that come with the product.
func Shipped(t Template) (Layout, bool) {
	switch t {
	case TemplateClient:
		return Layout{Sections: []Section{
			narrative("summary", "Executive Summary", 250, "What was tested, the overall security posture, the most serious problems and what to do first. For readers who read nothing else."),
			narrative("approach", "Scope and Approach", 200, "What was in scope, how the testing proceeded and which limits affected it. State only what the engagement record shows."),
			generated(BlockOverview),
			generated(BlockFindings),
			generated(BlockCoverage),
			narrative("recommendations", "Recommendations", 300, "What to do, in order of priority, grouped where one change resolves several findings."),
			generated(BlockSeverityScale),
			generated(BlockWork),
		}}, true
	case TemplateTechnical:
		return Layout{Sections: []Section{
			narrative("summary", "Technical Summary", 200, "The tested systems, the attack surface found and the confirmed weaknesses, for engineers."),
			narrative("attack", "Attack Narrative", 450, "The path the testing took, step by step: what was discovered, what was tried, what worked, what did not, and how weaknesses combined."),
			generated(BlockOverview),
			generated(BlockFindings),
			generated(BlockCoverage),
			generated(BlockRemediationPlan),
			generated(BlockSeverityScale),
			generated(BlockWork),
		}}, true
	case TemplateExecutive:
		return Layout{Sections: []Section{
			narrative("summary", "Summary for Leadership", 200, "The security posture in plain language, without jargon, commands or addresses."),
			narrative("risk", "Business Risk", 200, "What the findings mean for the business: operations, data, legal exposure and reputation. Do not invent monetary amounts."),
			narrative("priorities", "Priorities", 150, "The three to five decisions leadership should make, in order."),
			generated(BlockOverview),
			generated(BlockCoverage),
		}}, true
	default:
		return Layout{}, false
	}
}

// MUST stay in sync with the frontend editor (features/report-templates).
const (
	MaxSections     = 40
	MaxModelCalls   = 40
	MaxSectionTitle = 200
	MaxPrompt       = 2000
	MaxBody         = 20_000
	MaxCover        = 300
	MaxFooter       = 200
	MinWords        = 30
	MaxWords        = 2000
	DefaultWords    = 200

	// TemplateFileVersion is the version of the exported JSON file.
	TemplateFileVersion = 1
	// MaxTemplateFile bounds an imported file; a valid layout is far smaller.
	MaxTemplateFile = 1 << 20

	MaxTemplateName        = 100
	MaxTemplateDescription = 500
)

var (
	sectionID       = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	variableUse     = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	variableName    = regexp.MustCompile(`^\{\{\s*([a-z.]+)\s*\}\}$`)
	codeSpans       = regexp.MustCompile("(?s)```.*?(?:```|$)|~~~.*?(?:~~~|$)|`[^`\n]*`")
	severityCounted = []string{"findings.total", "findings.critical", "findings.high", "findings.medium", "findings.low", "findings.info"}
)

// Variables lists the names a fixed text, a section title and the cover may use.
var Variables = append([]string{"company", "client", "flow", "title", "date", "language"}, severityCounted...)

// outsideCode applies visit to the parts of Markdown that are not code, which keeps braces as
// a tested application prints them.
func outsideCode(text string, visit func(string) string) string {
	var out strings.Builder
	last := 0
	for _, span := range codeSpans.FindAllStringIndex(text, -1) {
		out.WriteString(visit(text[last:span[0]]))
		out.WriteString(text[span[0]:span[1]])
		last = span[1]
	}
	out.WriteString(visit(text[last:]))
	return out.String()
}

func checkVariables(text string) error {
	var unknown error
	outsideCode(text, func(part string) string {
		for _, use := range variableUse.FindAllString(part, -1) {
			m := variableName.FindStringSubmatch(use)
			if unknown == nil && (m == nil || !slices.Contains(Variables, m[1])) {
				unknown = fmt.Errorf("unknown variable %s", use)
			}
		}
		return part
	})
	return unknown
}

func expand(text string, values map[string]string) string {
	return outsideCode(text, func(part string) string {
		return variableUse.ReplaceAllStringFunc(part, func(use string) string {
			if m := variableName.FindStringSubmatch(use); m != nil {
				if value, ok := values[m[1]]; ok {
					return value
				}
			}
			return use
		})
	})
}

// Normalize trims the fields of a layout, drops what its section types do not use, gives
// sections without an ID one, and reports the first thing that is wrong.
func (l *Layout) Normalize() error {
	l.Cover, l.Footer, l.Accent = OneLine(l.Cover), OneLine(l.Footer), strings.TrimSpace(l.Accent)
	switch {
	case utf8.RuneCountInString(l.Cover) > MaxCover:
		return fmt.Errorf("the cover title must not exceed %d characters", MaxCover)
	case utf8.RuneCountInString(l.Footer) > MaxFooter:
		return fmt.Errorf("the footer must not exceed %d characters", MaxFooter)
	case variableUse.MatchString(l.Footer):
		return errors.New("the footer cannot use variables")
	case l.Accent != "" && !ValidAccent(l.Accent):
		return errors.New("the accent color must look like #CE1126")
	}
	if err := checkVariables(l.Cover); err != nil {
		return fmt.Errorf("cover title: %w", err)
	}
	if len(l.Sections) == 0 {
		return errors.New("a template needs at least one section")
	}

	total := 0
	used := map[string]bool{}
	for _, section := range l.flat() {
		total++
		if section.ID != "" {
			used[section.ID] = true
		}
	}
	if total > MaxSections {
		return fmt.Errorf("a template has at most %d sections", MaxSections)
	}

	seen := map[string]bool{}
	next := 0
	var check func(sections []Section, nested bool) error
	check = func(sections []Section, nested bool) error {
		for i := range sections {
			s := &sections[i]
			if s.ID == "" {
				for used["s"+strconv.Itoa(next)] {
					next++
				}
				s.ID = "s" + strconv.Itoa(next)
				used[s.ID] = true
			}
			if !sectionID.MatchString(s.ID) || seen[s.ID] {
				return fmt.Errorf("section %d: the id %q is not unique or not valid", i+1, s.ID)
			}
			seen[s.ID] = true
			if err := s.normalize(); err != nil {
				return fmt.Errorf("section %q: %w", s.label(), err)
			}
			if len(s.Sections) > 0 {
				if nested || (s.Type != SectionWritten && s.Type != SectionText) {
					return fmt.Errorf("section %q: only a top-level written or fixed text section has subsections", s.label())
				}
				if err := check(s.Sections, true); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return check(l.Sections, false)
}

func (s *Section) normalize() error {
	s.Title = OneLine(s.Title)
	if utf8.RuneCountInString(s.Title) > MaxSectionTitle {
		return fmt.Errorf("the title must not exceed %d characters", MaxSectionTitle)
	}
	if err := checkVariables(s.Title); err != nil {
		return err
	}

	switch s.When {
	case "", WhenAlways:
		s.When, s.WhenSeverity = "", ""
	case WhenFindings:
		s.WhenSeverity = ""
	case WhenSeverity:
		if !s.WhenSeverity.Valid() {
			return errors.New("the condition needs a severity")
		}
	default:
		return fmt.Errorf("unknown condition %q", s.When)
	}

	out := Section{ID: s.ID, Type: s.Type, Title: s.Title, When: s.When, WhenSeverity: s.WhenSeverity, Sections: s.Sections}
	switch s.Type {
	case SectionWritten, SectionRepeated:
		out.Prompt, out.Words = strings.TrimSpace(s.Prompt), s.Words
		if out.Words == 0 {
			out.Words = DefaultWords
		}
		switch {
		case s.Title == "":
			return errors.New("the title is required")
		case out.Prompt == "":
			return errors.New("the prompt is required")
		case utf8.RuneCountInString(out.Prompt) > MaxPrompt:
			return fmt.Errorf("the prompt must not exceed %d characters", MaxPrompt)
		case out.Words < MinWords || out.Words > MaxWords:
			return fmt.Errorf("the length must be %d to %d words", MinWords, MaxWords)
		}
		if s.Type == SectionRepeated {
			if !s.Severity.Valid() {
				return errors.New("choose the lowest severity it runs for")
			}
			out.Severity = s.Severity
			break
		}
		for _, data := range allData {
			if slices.Contains(s.Shows, data) {
				out.Shows = append(out.Shows, data)
			}
		}
		for _, data := range s.Shows {
			if !slices.Contains(allData, data) {
				return fmt.Errorf("unknown data %q", data)
			}
		}
	case SectionText:
		out.Body = strings.ReplaceAll(strings.Trim(s.Body, "\n"), "\r\n", "\n")
		switch {
		case s.Title == "":
			return errors.New("the title is required")
		case strings.TrimSpace(out.Body) == "" && len(s.Sections) == 0:
			return errors.New("the text is required")
		case utf8.RuneCountInString(out.Body) > MaxBody:
			return fmt.Errorf("the text must not exceed %d characters", MaxBody)
		}
		if err := checkVariables(out.Body); err != nil {
			return err
		}
	case SectionGenerated:
		if _, ok := blockTitles[s.Block]; !ok {
			return fmt.Errorf("unknown block %q", s.Block)
		}
		out.Block = s.Block
	default:
		return fmt.Errorf("unknown section type %q", s.Type)
	}
	*s = out
	return nil
}

func (s Section) label() string {
	if s.Title != "" {
		return s.Title
	}
	if title := blockTitles[s.Block]; title != "" {
		return title
	}
	return s.ID
}

// flat lists the sections and their subsections in the order of the document.
func (l Layout) flat() []Section {
	var out []Section
	for _, section := range l.Sections {
		out = append(out, section)
		out = append(out, section.Sections...)
	}
	return out
}

// TemplateFile is the form a template is exported and imported in.
type TemplateFile struct {
	Version     int    `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Layout
}

// Encode writes the file of a template.
func (f TemplateFile) Encode() ([]byte, error) {
	f.Version = TemplateFileVersion
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode the template: %w", err)
	}
	return append(out, '\n'), nil
}

// DecodeTemplateFile reads an exported file and checks it as strictly as input of a user.
func DecodeTemplateFile(data []byte) (TemplateFile, error) {
	var file TemplateFile
	if len(data) > MaxTemplateFile {
		return file, fmt.Errorf("the file must not exceed %d KB", MaxTemplateFile>>10)
	}
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return file, fmt.Errorf("the file is not a report template: %w", err)
	}
	if head.Version != TemplateFileVersion {
		return file, fmt.Errorf("the file has version %d; only version %d can be read", head.Version, TemplateFileVersion)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return file, fmt.Errorf("the file is not a report template: %w", err)
	}
	if decoder.More() {
		return file, errors.New("the file holds more than one template")
	}
	return file, nil
}

// NormalizeName checks the name and the description of a template.
func NormalizeName(name, description string) (string, string, error) {
	name, description = OneLine(name), strings.TrimSpace(description)
	switch {
	case name == "":
		return "", "", errors.New("the name is required")
	case utf8.RuneCountInString(name) > MaxTemplateName:
		return "", "", fmt.Errorf("the name must not exceed %d characters", MaxTemplateName)
	case utf8.RuneCountInString(description) > MaxTemplateDescription:
		return "", "", fmt.Errorf("the description must not exceed %d characters", MaxTemplateDescription)
	}
	return name, description, nil
}
