package report

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"unicode/utf8"
)

//go:embed prompts/*.tmpl
var promptFiles embed.FS

var prompts = template.Must(template.ParseFS(promptFiles, "prompts/*.tmpl"))

// Completer asks a model for one answer. It is called once per section.
type Completer func(ctx context.Context, system, user string) (string, error)

const (
	// recordBudget is the size in bytes the engagement record is cut to, so that it fits the
	// context of a small local model beside the prompt and the answer.
	recordBudget = 60_000
	// findingBudget is the part of the record findings may take.
	findingBudget = 30_000
)

// ErrNoChange is returned by Revise when the model changed no section.
var ErrNoChange = errors.New("the instruction changed nothing in the narrative sections")

// job is one section, or one finding of a repeated section, that a model writes.
type job struct {
	key, place, title, user string
}

func (in Input) jobs(findings []Finding) ([]job, []error) {
	var written, repeated []Section
	for _, section := range in.Layout.flat() {
		switch {
		case !section.applies(findings):
		case section.Type == SectionWritten:
			written = append(written, section)
		case section.Type == SectionRepeated:
			repeated = append(repeated, section)
		}
	}

	var jobs []job
	for _, s := range written {
		jobs = append(jobs, job{
			key: s.ID, place: s.Title, title: s.Title,
			user: fmt.Sprintf("Section: %s\nPurpose: %s\nLength: about %d words.\n\n<engagement_record>\n%s\n</engagement_record>",
				s.Title, s.Prompt, s.Words, engagementRecord(in, s.Shows)),
		})
	}

	// Written sections come first, so a long list of findings never takes their share of the calls.
	var skipped []error
	for _, s := range repeated {
		left := 0
		for i, f := range findings {
			if f.Severity.rank() > s.Severity.rank() {
				continue
			}
			if len(jobs) >= MaxModelCalls {
				left++
				continue
			}
			one := in
			one.Findings, one.Work = findings[i:i+1], nil
			jobs = append(jobs, job{
				key: repeatedKey(s, f), place: s.Title + ": " + OneLine(f.Title), title: s.Title,
				user: fmt.Sprintf("Section: %s\nPurpose: %s\nLength: about %d words.\nWrite about this one finding only: %s\n\n<engagement_record>\n%s\n</engagement_record>",
					s.Title, s.Prompt, s.Words, OneLine(f.Title), engagementRecord(one, []Data{DataFindings})),
			})
		}
		if left > 0 {
			skipped = append(skipped, fmt.Errorf("section %q: %d findings got no text, a report asks the model at most %d times",
				s.Title, left, MaxModelCalls))
		}
	}
	return jobs, skipped
}

// Compose writes the narrative of the layout. A section that fails is left out and reported in
// the joined error beside the ones that succeeded.
func Compose(ctx context.Context, complete Completer, in Input) (map[string]string, error) {
	system, err := prompt("composer.tmpl", in)
	if err != nil {
		return nil, err
	}

	jobs, failures := in.jobs(Sorted(in.Findings))
	texts := make(map[string]string)
	for _, j := range jobs {
		answer, err := complete(ctx, system, j.user)
		if err == nil {
			if answer = cleanAnswer(answer, j.title); answer == "" {
				err = errors.New("the model returned no text")
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("section %q: %w", j.place, err))
			if ctx.Err() != nil {
				break
			}
			continue
		}
		texts[j.key] = answer
	}

	return texts, errors.Join(failures...)
}

// writtenText is a text a model wrote that the document shows, or would show once it exists.
type writtenText struct{ key, place, text string }

// written lists the narrative of the sections the document currently has, in their order.
func (in Input) written() []writtenText {
	findings := Sorted(in.Findings)
	var out []writtenText
	var walk func(sections []Section)
	walk = func(sections []Section) {
		for _, s := range sections {
			if !s.applies(findings) {
				continue
			}
			switch s.Type {
			case SectionWritten:
				out = append(out, writtenText{s.ID, s.Title, in.Narrative[s.ID]})
			case SectionRepeated:
				for _, f := range findings {
					key := repeatedKey(s, f)
					if text := in.Narrative[key]; text != "" && f.Severity.rank() <= s.Severity.rank() {
						out = append(out, writtenText{key, s.Title + ": " + OneLine(f.Title), text})
					}
				}
			}
			walk(s.Sections)
		}
	}
	walk(in.Layout.Sections)
	return out
}

var sectionPattern = regexp.MustCompile(`(?s)<section key="([a-z0-9_/-]+)">\s*(.*?)\s*</section>`)

// Revise applies a plain-language instruction to the narrative and returns the complete new
// set of texts. Keys the document does not have are ignored.
func Revise(ctx context.Context, complete Completer, in Input, instruction string) (map[string]string, error) {
	system, err := prompt("reviser.tmpl", in)
	if err != nil {
		return nil, err
	}

	var user strings.Builder
	fmt.Fprintf(&user, "<instruction>\n%s\n</instruction>\n\n", instruction)
	// Texts the document does not show now are kept for when it does again.
	revised := make(map[string]string)
	for _, section := range in.Layout.flat() {
		for key, text := range in.Narrative {
			if key == section.ID || section.Type == SectionRepeated && strings.HasPrefix(key, section.ID+"/") {
				revised[key] = text
			}
		}
	}
	shown := make(map[string]bool)
	for _, part := range in.written() {
		revised[part.key], shown[part.key] = part.text, true
		fmt.Fprintf(&user, "<section key=\"%s\">\n%s\n</section>\n\n", part.key, part.text)
	}
	fmt.Fprintf(&user, "<engagement_record>\n%s\n</engagement_record>", engagementRecord(in, allData))

	answer, err := complete(ctx, system, user.String())
	if err != nil {
		return nil, err
	}

	changed := false
	for _, match := range sectionPattern.FindAllStringSubmatch(answer, -1) {
		if key := match[1]; shown[key] && match[2] != "" && match[2] != revised[key] {
			revised[key] = match[2]
			changed = true
		}
	}
	if !changed {
		return nil, ErrNoChange
	}
	return revised, nil
}

// Extract lists the findings a model reads out of the work of a flow that recorded none.
// Ratings follow Rate, so a scorable vector overrides the severity the model named.
func Extract(ctx context.Context, complete Completer, in Input) ([]Finding, error) {
	system, err := prompt("extractor.tmpl", in)
	if err != nil {
		return nil, err
	}

	answer, err := complete(ctx, system, "<engagement_record>\n"+engagementRecord(in, allData)+"\n</engagement_record>")
	if err != nil {
		return nil, err
	}

	start, end := strings.Index(answer, "["), strings.LastIndex(answer, "]")
	if start < 0 || end < start {
		return nil, errors.New("the model returned no list of findings")
	}
	var raw []map[string]any
	if err := json.Unmarshal([]byte(answer[start:end+1]), &raw); err != nil {
		return nil, fmt.Errorf("the model returned a malformed list of findings: %w", err)
	}

	findings := make([]Finding, 0, len(raw))
	for _, item := range raw {
		field := func(name string) string { return strings.TrimSpace(plain(item[name])) }
		finding := Finding{
			Title:          OneLine(field("title")),
			CVE:            field("cve"),
			CWE:            field("cwe"),
			Target:         OneLine(field("target")),
			Description:    field("description"),
			ProofOfConcept: field("proof_of_concept"),
			Impact:         field("impact"),
			Remediation:    field("remediation"),
		}
		if finding.Title == "" {
			continue
		}
		finding.Severity, finding.Score, finding.Vector = Rate(field("severity"), field("cvss_vector"))
		findings = append(findings, finding)
	}
	return findings, nil
}

// plain reads a field a model may have sent as a list instead of the text it was asked for.
func plain(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		items := make([]string, 0, len(v))
		for _, item := range v {
			items = append(items, plain(item))
		}
		return strings.Join(items, "\n")
	case float64:
		return fmt.Sprint(v)
	default:
		return ""
	}
}

// Rate settles the rating of a finding: a vector that can be scored decides both the score and
// the severity, otherwise the named severity stands, and an unknown one becomes informational.
func Rate(severity, vector string) (Severity, *float64, string) {
	if vector = strings.TrimSpace(vector); vector != "" {
		if score, err := ScoreCVSS(vector); err == nil {
			return SeverityForScore(score), &score, strings.ToUpper(vector)
		}
	}
	named := Severity(strings.ToLower(strings.TrimSpace(severity)))
	if named == "informational" || !named.Valid() {
		named = SeverityInfo
	}
	return named, nil, ""
}

func prompt(name string, in Input) (string, error) {
	language := in.Language
	if language == "" {
		language = "English"
	}
	var out strings.Builder
	if err := prompts.ExecuteTemplate(&out, name, struct{ Language string }{language}); err != nil {
		return "", fmt.Errorf("failed to render prompt %s: %w", name, err)
	}
	return out.String(), nil
}

// engagementRecord is what a model reads: the parts of the engagement shows names.
func engagementRecord(in Input, shows []Data) string {
	var record strings.Builder
	fmt.Fprintf(&record, "Engagement: %s\n", in.Title)

	findings := Sorted(in.Findings)
	if slices.Contains(shows, DataStatistics) {
		counts := countBySeverity(findings)
		fmt.Fprintf(&record, "Findings: %d in total", len(findings))
		for _, severity := range severityOrder {
			if counts[severity] > 0 {
				fmt.Fprintf(&record, ", %d %s", counts[severity], severity)
			}
		}
		record.WriteString("\n")
	}

	if slices.Contains(shows, DataFindings) && len(findings) > 0 {
		each := max(findingBudget/len(findings), 400)
		for _, finding := range findings {
			if record.Len() > findingBudget {
				fmt.Fprintf(&record, "\n- %s [%s]", OneLine(finding.Title), finding.Severity)
				continue
			}
			fmt.Fprintf(&record, "\n## Finding: %s\nSeverity: %s\nAffected: %s\nStatus: %s\n%s\n",
				OneLine(finding.Title), finding.rating(nil), finding.Target, humanStatus(finding.Status),
				cut("Description: "+finding.Description+"\nImpact: "+finding.Impact+"\nRemediation: "+finding.Remediation, each))
		}
	}

	scope, results := slices.Contains(shows, DataScope), slices.Contains(shows, DataResults)
	if (scope || results) && len(in.Work) > 0 {
		each := max((recordBudget-record.Len())/len(in.Work), 200)
		for _, item := range in.Work {
			kind := "Task"
			if item.Subtask {
				kind = "Subtask"
			}
			// Without the results, only what was asked of a task says what was in scope.
			var body string
			switch {
			case scope && results:
				body = item.Input + "\nResult: " + item.Result
			case results:
				body = "Result: " + item.Result
			case item.Subtask:
				continue
			default:
				body = item.Input
			}
			fmt.Fprintf(&record, "\n## %s: %s [%s]\n%s\n", kind, OneLine(item.Title), item.Status, cut(strings.TrimSpace(body), each))
		}
	}

	return cut(record.String(), recordBudget)
}

func cut(text string, size int) string {
	if len(text) <= size {
		return text
	}
	for size > 0 && !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size] + "\n[cut]"
}

var (
	thinkingPattern = regexp.MustCompile(`(?s)^\s*<think(?:ing)?>.*?</think(?:ing)?>`)
	wrapperPattern  = regexp.MustCompile("(?s)^```(?:markdown|md)?\\s*\\n(.*)\\n```$")
)

func cleanAnswer(answer, title string) string {
	answer = strings.TrimSpace(thinkingPattern.ReplaceAllString(answer, ""))
	if m := wrapperPattern.FindStringSubmatch(answer); m != nil && !strings.Contains(m[1], "```") {
		answer = strings.TrimSpace(m[1])
	}
	first, rest, _ := strings.Cut(answer, "\n")
	if m := atxHeading.FindStringSubmatch(first); m != nil && strings.EqualFold(strings.Trim(m[2], " #*"), title) {
		answer = strings.TrimSpace(rest)
	}
	return answer
}
