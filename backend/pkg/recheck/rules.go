package recheck

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Response is what a server answered. Truncated means that the body was longer than what is read.
type Response struct {
	Status    int
	Header    http.Header
	Body      string
	Truncated bool
}

type rule struct {
	// baseline and probes make the values of the parameter from the one it has and the marker.
	baseline func(value, marker string) string
	probes   func(value, marker string) []string
	// shows looks for the sign of the weakness. An error says why the answer cannot tell.
	shows func(request string, response Response, marker string) (bool, error)
	// inBody means that the sign stands in the body, so that a body cut short cannot rule it out.
	inBody bool
	proof  string
}

var rules = map[Check]rule{
	// The suffix .invalid is reserved and never resolves (RFC 2606).
	OpenRedirect: {
		baseline: func(_, marker string) string { return "/" + marker },
		probes: func(_, marker string) []string {
			return []string{"https://" + marker + ".invalid/", "//" + marker + ".invalid/"}
		},
		shows: redirectsAway,
		proof: "the server answered with a redirect to a random host that was made up for this check",
	},
	ScriptInjection: {
		baseline: func(_, marker string) string { return marker },
		probes: func(_, marker string) []string {
			return []string{`"'></script><script>` + marker + `</script>`}
		},
		shows:  holdsScript,
		inBody: true,
		proof:  "a script with a random marker that was made up for this check came back as a script element of the HTML page",
	},
	PathTraversal: {
		baseline: func(_, marker string) string { return upwards + marker },
		probes: func(_, _ string) []string {
			return []string{upwards + "etc/passwd", "/etc/passwd", upwards + "windows/win.ini"}
		},
		shows:  holdsSystemFile,
		inBody: true,
		proof:  "the answer held the contents of a system file, /etc/passwd or win.ini",
	},
	SQLError: {
		baseline: func(value, _ string) string { return value },
		probes:   func(value, _ string) []string { return []string{value + "'"} },
		shows:    holdsSyntaxError,
		inBody:   true,
		proof:    "a single quote after the value of the parameter brought up a syntax error of the database",
	},
}

var upwards = strings.Repeat("../", 10)

var (
	errCut        = errors.New("the page is longer than what is read of it")
	errCompressed = errors.New("the page came back compressed")
	errPolicy     = errors.New("the script came back unescaped, but the page has a Content-Security-Policy that may stop it")
	errNoPage     = errors.New("the page cannot be parsed")
)

// Judge decides from the answers to Baseline and to one of the Probes. Only a sign of the weakness
// that the baseline does not show counts. An error says why the answers cannot tell.
func (p Plan) Judge(probe string, baseline, response Response) (bool, error) {
	found, err := p.rule.shows(probe, response, p.marker)
	if err != nil {
		return false, err
	}
	if !found {
		if response.Truncated && p.rule.inBody {
			return false, errCut
		}
		return false, nil
	}

	usual, err := p.rule.shows(p.Baseline, baseline, p.marker)
	switch {
	case err != nil:
		return false, err
	case usual:
		return false, nil
	case baseline.Truncated && p.rule.inBody:
		return false, errCut
	}
	return true, nil
}

var redirects = []int{
	http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
	http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
}

// redirectsAway resolves the location as a browser does: a marker in the path or in the query of
// the tested host leads nowhere else.
func redirectsAway(request string, response Response, marker string) (bool, error) {
	locations := response.Header.Values("Location")
	if !slices.Contains(redirects, response.Status) || len(locations) != 1 {
		return false, nil
	}
	from, err := url.Parse(request)
	if err != nil {
		return false, nil
	}
	to, err := from.Parse(strings.ReplaceAll(strings.TrimSpace(locations[0]), `\`, "/"))
	if err != nil {
		return false, nil
	}
	return (to.Scheme == "http" || to.Scheme == "https") && to.Hostname() == marker+".invalid", nil
}

// holdsScript parses the page as a browser does, so that a script inside a comment, a text field or
// a template, where it does not run, is no sign.
func holdsScript(_ string, response Response, marker string) (bool, error) {
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	disposition, _, _ := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
	if media != "text/html" || disposition == "attachment" || response.Status/100 == 3 {
		return false, nil
	}
	if compressed(response) {
		return false, errCompressed
	}
	page, err := html.Parse(strings.NewReader(response.Body))
	if err != nil {
		return false, errNoPage
	}
	for node := range page.Descendants() {
		if !runs(node, marker) {
			continue
		}
		if len(response.Header.Values("Content-Security-Policy")) > 0 {
			return false, errPolicy
		}
		return true, nil
	}
	return false, nil
}

func runs(node *html.Node, script string) bool {
	if node.Type != html.ElementNode || node.Data != "script" || node.Namespace == "math" {
		return false
	}
	if node.FirstChild == nil || node.FirstChild.Data != script {
		return false
	}
	for ancestor := range node.Ancestors() {
		if ancestor.Data == "template" {
			return false
		}
	}
	return true
}

var (
	rootEntry = regexp.MustCompile(`root:[^:\s]*:0:0:[^:\n]*:/[^:\n]*:`)
	iniParts  = []string{"[fonts]", "[extensions]"}
)

func holdsSystemFile(_ string, response Response, _ string) (bool, error) {
	if compressed(response) {
		return false, errCompressed
	}
	text := html.UnescapeString(response.Body)
	if rootEntry.MatchString(text) {
		return true, nil
	}
	text = strings.ToLower(text)
	for _, part := range iniParts {
		if !strings.Contains(text, part) {
			return false, nil
		}
	}
	return true, nil
}

// Errors of the SQL parser alone. A failed conversion ("invalid input syntax for type integer")
// shows that the quote arrived as data, which is the opposite of an injection.
var syntaxErrors = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`You have an error in your SQL syntax`,
	`syntax error at or near "`,
	`unterminated quoted string at or near`,
	`unrecognized token: "`,
	`near "[^"\n]{0,200}": syntax error`,
	`Unclosed quotation mark after the character string`,
	`Incorrect syntax near '`,
	`ORA-00933\b`,
	`ORA-01756\b`,
	`quoted string not properly terminated`,
	`SQLSTATE\[42000\]: Syntax error`,
}, "|"))

func holdsSyntaxError(_ string, response Response, _ string) (bool, error) {
	if compressed(response) {
		return false, errCompressed
	}
	return syntaxErrors.MatchString(html.UnescapeString(response.Body)), nil
}

// compressed reports a body in an encoding nobody asked for.
func compressed(response Response) bool {
	encoding := strings.TrimSpace(response.Header.Get("Content-Encoding"))
	return encoding != "" && !strings.EqualFold(encoding, "identity")
}
