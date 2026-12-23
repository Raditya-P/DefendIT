package livebrowser

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	// hiddenSecret has no space, so that redacting a text twice changes nothing the second time.
	hiddenSecret     = "[hidden-password]"
	minSecretLength  = 3
	maxTypedSecrets  = 100
	maxSecretVariant = 4096
)

// passwordFields matches the value of a field whose name says it holds a password, in a form body
// and in JSON.
var passwordFields = regexp.MustCompile(
	`(?i)((?:^|[&?])[^&=\s"]*(?:passw|passwd|pwd|secret)[^&=\s"]*=)[^&\s"]+|` +
		`("[^"]*(?:passw|pwd|secret)[^"]*"\s*:\s*")(?:\\.|[^"\\])*`)

// secrets remembers the passwords the user typed into a session, so that nothing the agents
// read from it repeats them.
type secrets struct {
	mx     sync.Mutex
	values map[string]string
	order  []string
}

// remember keeps the value of one field; a later value of the same field replaces the earlier one.
func (s *secrets) remember(field, value string) {
	if len(value) < minSecretLength || len(value) > maxSecretVariant {
		return
	}
	s.mx.Lock()
	defer s.mx.Unlock()

	if s.values == nil {
		s.values = map[string]string{}
	}
	if _, known := s.values[field]; !known {
		s.order = append(s.order, field)
		if len(s.order) > maxTypedSecrets {
			delete(s.values, s.order[0])
			s.order = s.order[1:]
		}
	}
	s.values[field] = value
}

// redact removes every remembered password from text, in the encodings a page or a request
// commonly carries it.
func (s *secrets) redact(text string) string {
	s.mx.Lock()
	defer s.mx.Unlock()

	if len(s.values) == 0 {
		return text
	}

	var variants []string
	for _, value := range s.values {
		quoted, _ := json.Marshal(value)
		variants = append(variants,
			value,
			url.QueryEscape(value),
			url.PathEscape(value),
			strings.Trim(string(quoted), `"`),
			html.EscapeString(value),
			base64.StdEncoding.EncodeToString([]byte(value)),
		)
	}
	// Longest first, so that a password contained in another one does not leave its rest behind.
	slices.SortFunc(variants, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, variant := range slices.Compact(variants) {
		text = strings.ReplaceAll(text, variant, hiddenSecret)
	}
	return passwordFields.ReplaceAllString(text, "${1}${2}"+hiddenSecret)
}
