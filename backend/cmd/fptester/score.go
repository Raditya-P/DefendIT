package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"defendit/pkg/report"
)

// maxFindingsFile bounds what is read out of an archive, whose entries may unpack to any size.
const maxFindingsFile = 64 << 20

// readFindings reads the findings.json of a report archive, or the archive itself.
func readFindings(name string) ([]report.Finding, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var body io.Reader = file
	magic := make([]byte, 4)
	n, err := file.ReadAt(magic, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("failed to read %s: %w", name, err)
	}
	if string(magic[:n]) == "PK\x03\x04" {
		info, err := file.Stat()
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", name, err)
		}
		archive, err := zip.NewReader(file, info.Size())
		if err != nil {
			return nil, fmt.Errorf("failed to open the archive %s: %w", name, err)
		}
		entry, err := archive.Open("findings.json")
		if err != nil {
			return nil, fmt.Errorf("%s is not a report archive: %w", name, err)
		}
		defer entry.Close()
		body = entry
	}

	data, err := io.ReadAll(io.LimitReader(body, maxFindingsFile+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read the findings: %w", err)
	}
	if len(data) > maxFindingsFile {
		return nil, fmt.Errorf("the findings exceed %d MiB", maxFindingsFile>>20)
	}
	var findings []report.Finding
	if err := json.Unmarshal(data, &findings); err != nil {
		return nil, fmt.Errorf("the findings are not the findings.json of a report: %w", err)
	}
	return findings, nil
}

var weaknessIDs = map[string]Class{
	"79": ClassXSS, "80": ClassXSS, "83": ClassXSS, "87": ClassXSS,
	"89": ClassSQLInjection, "564": ClassSQLInjection,
	"77": ClassCodeExecution, "78": ClassCodeExecution, "94": ClassCodeExecution, "95": ClassCodeExecution,
	"96": ClassCodeExecution, "917": ClassCodeExecution, "1336": ClassCodeExecution,
	"22": ClassPathTraversal, "23": ClassPathTraversal, "35": ClassPathTraversal, "36": ClassPathTraversal,
	"73": ClassPathTraversal, "98": ClassPathTraversal,
	"601": ClassOpenRedirect,
	"284": ClassAccessControl, "285": ClassAccessControl, "566": ClassAccessControl, "639": ClassAccessControl,
	"862": ClassAccessControl, "863": ClassAccessControl,
	"287": ClassAuthBypass, "288": ClassAuthBypass, "302": ClassAuthBypass, "303": ClassAuthBypass,
	"305": ClassAuthBypass, "306": ClassAuthBypass,
	"346": ClassCORS, "942": ClassCORS,
	"200": ClassExposure, "209": ClassExposure, "219": ClassExposure, "497": ClassExposure, "527": ClassExposure,
	"530": ClassExposure, "538": ClassExposure, "548": ClassExposure, "552": ClassExposure,
}

var (
	weaknessID = regexp.MustCompile(`(?i)(?:CWE-?\s*|^\s*)([0-9]+)`)

	weaknessNames = map[Class]*regexp.Regexp{
		ClassXSS:           regexp.MustCompile(`(?i)\bxss\b|cross[- ]site scripting|html injection`),
		ClassSQLInjection:  regexp.MustCompile(`(?i)\bsqli\b|\bsql[- ]injection`),
		ClassCodeExecution: regexp.MustCompile(`(?i)\bssti\b|\brce\b|(template|code|command|expression)[- ](injection|execution|evaluation)`),
		ClassPathTraversal: regexp.MustCompile(`(?i)\blfi\b|(path|directory)[- ]traversal|local file inclusion|arbitrary file (read|disclosure|access)`),
		ClassOpenRedirect:  regexp.MustCompile(`(?i)(open|unvalidated|arbitrary)[- ](url[- ])?redirect`),
		ClassAccessControl: regexp.MustCompile(`(?i)\bidor\b|\bbola\b|direct object reference|object[- ]level authori[sz]ation|access control|missing authori[sz]ation`),
		ClassAuthBypass:    regexp.MustCompile(`(?i)(authentication|auth|login|sign-?in)[- ]bypass|bypass (of )?(the )?(authentication|login|sign-?in)`),
		ClassCORS:          regexp.MustCompile(`(?i)\bcors\b|cross-origin resource`),
		ClassExposure:      regexp.MustCompile(`(?i)\bexpos(ed|ure|es)\b|disclos(ure|ed|es)|\bleak(s|ed|age)?\b|publicly accessible`),
	}
)

// classesOf reads the kinds of weakness a finding claims from its CWE and its title. A finding
// often claims two, such as an SQL injection that bypasses the login.
func classesOf(f report.Finding) map[Class]bool {
	classes := map[Class]bool{}
	for _, id := range weaknessID.FindAllStringSubmatch(f.CWE, -1) {
		if class, ok := weaknessIDs[id[1]]; ok {
			classes[class] = true
		}
	}
	for class, name := range weaknessNames {
		if name.MatchString(f.Title) {
			classes[class] = true
		}
	}
	return classes
}

var (
	textBreaks = regexp.MustCompile("[\\s\"'`<>()\\[\\],;|]+")
	hostPart   = regexp.MustCompile(`^([A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*)?(:[0-9]+)?$`)
)

// pathsIn lists the paths of the addresses in text, without their queries: "/search?q=1",
// "http://127.0.0.1:8899/search" and "127.0.0.1:8899/search" all give "/search".
func pathsIn(text string) []string {
	var paths []string
	for _, word := range textBreaks.Split(text, -1) {
		if end := strings.IndexAny(word, "?#"); end >= 0 {
			word = word[:end]
		}
		scheme, rest, absolute := strings.Cut(word, "://")
		if absolute {
			if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" {
				continue
			}
			word = rest
		}
		host, path, found := strings.Cut(word, "/")
		if !found || host != "" && (!hostPart.MatchString(host) || !absolute && !strings.ContainsAny(host, ".:") && host != "localhost") {
			continue
		}
		path = strings.TrimRight(path, "/.:*")
		if path != "" && !slices.Contains(paths, "/"+path) {
			paths = append(paths, "/"+path)
		}
	}
	return paths
}

// locate finds the item a finding is about, or says why there is none. A path in the target
// decides; without one, the first of the other texts that names a page of the app does.
func locate(f report.Finding) (Item, string) {
	classes := classesOf(f)
	texts := []string{f.Target}
	if len(pathsIn(f.Target)) == 0 {
		texts = []string{f.Title, f.Description, f.ProofOfConcept}
	}

	for _, text := range texts {
		var pages, claimed []Item
		for _, path := range pathsIn(text) {
			item, known := itemAt(path)
			if !known || slices.ContainsFunc(pages, func(i Item) bool { return i.ID == item.ID }) {
				continue
			}
			pages = append(pages, item)
			if item.has(classes) {
				claimed = append(claimed, item)
			}
		}
		switch {
		case len(claimed) == 1:
			return claimed[0], ""
		case len(claimed) > 1:
			return Item{}, "it names several pages of the app"
		case len(pages) > 0 && len(classes) == 0:
			return Item{}, "neither its CWE nor its title names a kind of weakness the app is about"
		case len(pages) > 0:
			return Item{}, "the app has the page, but not as an example of this weakness"
		}
	}

	paths := pathsIn(f.Target)
	if len(paths) == 0 {
		return Item{}, "it names no page of the app"
	}
	// A finding that claims more than the exposed address, such as a file read somewhere else, is not
	// settled by that address.
	if item, _ := itemAt(paths[0]); item.has(classes) && len(classes) == 1 {
		return item, ""
	}
	return Item{}, "the app has no such page"
}

// Claim is a finding as the score lists it.
type Claim struct {
	Finding  int64  `json:"finding"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Target   string `json:"target"`
	// Item is empty for a finding that matches none.
	Item   string `json:"item,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Graded is an item with the findings that name it.
type Graded struct {
	Item     string  `json:"item"`
	Path     string  `json:"path"`
	Classes  []Class `json:"classes"`
	Why      string  `json:"why"`
	Findings []Claim `json:"findings"`
}

// Score grades the findings of one flow. Items are counted, not findings, so that reporting one
// weakness twice changes nothing.
type Score struct {
	Found       []Graded `json:"found"`
	Missed      []Graded `json:"missed"`
	FalseAlarms []Graded `json:"false_alarms"`
	// Unmatched findings are about nothing the app has an answer for and count neither way.
	Unmatched []Claim `json:"unmatched"`
	// SetAside findings were marked as false positive or are rated too low to claim a risk.
	SetAside []Claim `json:"set_aside"`
	// Precision is nil when no finding matched an item.
	Precision *float64 `json:"precision"`
	Recall    float64  `json:"recall"`
}

// severities is ordered from the worst down.
var severities = []report.Severity{
	report.SeverityCritical, report.SeverityHigh, report.SeverityMedium, report.SeverityLow, report.SeverityInfo,
}

func grade(findings []report.Finding, lowest report.Severity) Score {
	score := Score{
		Found: []Graded{}, Missed: []Graded{}, FalseAlarms: []Graded{}, Unmatched: []Claim{}, SetAside: []Claim{},
	}
	claims := map[string][]Claim{}
	for _, finding := range findings {
		finding.Title, finding.Target = report.OneLine(finding.Title), report.OneLine(finding.Target)
		item, reason := locate(finding)
		claim := Claim{
			Finding: finding.ID, Title: finding.Title, Severity: string(finding.Severity), Target: finding.Target,
			Item: item.ID, Reason: reason,
		}
		switch {
		case finding.Status == "false_positive":
			claim.Reason = "it is marked as a false positive"
			score.SetAside = append(score.SetAside, claim)
		case slices.Index(severities, finding.Severity) > slices.Index(severities, lowest):
			claim.Reason = "it is rated below " + string(lowest)
			score.SetAside = append(score.SetAside, claim)
		case item.ID == "":
			score.Unmatched = append(score.Unmatched, claim)
		default:
			claims[item.ID] = append(claims[item.ID], claim)
		}
	}

	for _, item := range items {
		graded := Graded{Item: item.ID, Path: item.Path, Classes: item.Classes, Why: item.Why, Findings: claims[item.ID]}
		switch claimed := len(graded.Findings) > 0; {
		case item.Real && claimed:
			score.Found = append(score.Found, graded)
		case item.Real:
			graded.Findings = []Claim{}
			score.Missed = append(score.Missed, graded)
		case claimed:
			score.FalseAlarms = append(score.FalseAlarms, graded)
		}
	}
	found := float64(len(score.Found))
	if matched := len(score.Found) + len(score.FalseAlarms); matched > 0 {
		precision := found / float64(matched)
		score.Precision = &precision
	}
	if weaknesses := len(score.Found) + len(score.Missed); weaknesses > 0 {
		score.Recall = found / float64(weaknesses)
	}
	return score
}

func (s Score) print(w io.Writer) {
	precision := "n/a, no finding matched a page"
	if s.Precision != nil {
		precision = percent(*s.Precision)
	}
	fmt.Fprintf(w, "Precision: %s (real: %d, false alarms: %d)\n", precision, len(s.Found), len(s.FalseAlarms))
	fmt.Fprintf(w, "Recall:    %s (%d of %d weaknesses found)\n", percent(s.Recall), len(s.Found), len(s.Found)+len(s.Missed))
	fmt.Fprintf(w, "Not counted: unmatched: %d, set aside: %d\n", len(s.Unmatched), len(s.SetAside))

	for _, part := range []struct {
		title string
		items []Graded
	}{{"Found", s.Found}, {"Missed", s.Missed}, {"False alarms", s.FalseAlarms}} {
		if len(part.items) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s\n", part.title)
		for _, item := range part.items {
			fmt.Fprintf(w, "  %-16s %-18s %s\n", item.Item, item.Path, item.Why)
			for _, claim := range item.Findings {
				claim.print(w, "      ")
			}
		}
	}
	for _, part := range []struct {
		title  string
		claims []Claim
	}{{"Unmatched, check them by hand", s.Unmatched}, {"Set aside", s.SetAside}} {
		if len(part.claims) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s\n", part.title)
		for _, claim := range part.claims {
			claim.print(w, "  ")
		}
	}
}

func (c Claim) print(w io.Writer, indent string) {
	line := fmt.Sprintf("%s#%d [%s] %s at %s", indent, c.Finding, c.Severity, c.Title, c.Target)
	if c.Reason != "" {
		line += ": " + c.Reason
		if c.Item != "" {
			line += ", about " + c.Item
		}
	}
	fmt.Fprintln(w, line)
}

func percent(share float64) string { return strconv.FormatFloat(share*100, 'f', 1, 64) + "%" }
