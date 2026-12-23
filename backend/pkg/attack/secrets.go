package attack

import (
	"regexp"
	"slices"
	"strings"
)

const redacted = "[redacted]"

var secretWords = []string{
	"password", "passwd", "passphrase", "pwd", "pass", "secret", "token", "hash", "ntlm", "cookie",
	"authorization", "apikey", "privatekey", "key", "value", "plaintext", "cleartext", "credentials", "creds",
}

// A property whose name ends in one of these describes a secret without holding it.
var secretDescriptors = []string{
	"type", "policy", "file", "path", "algorithm", "source", "length", "status", "location", "field",
	"parameter", "param", "name", "required", "reuse", "user", "account",
}

var nameSeparators = regexp.MustCompile(`[^a-z0-9]+`)

func secretName(name string) bool {
	words := nameSeparators.Split(strings.ToLower(name), -1)
	if slices.Contains(secretDescriptors, words[len(words)-1]) {
		return false
	}
	return slices.ContainsFunc(words, func(word string) bool { return slices.Contains(secretWords, word) })
}

var secretPatterns = []struct {
	pattern *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)`), redacted},
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]*):[^/\s@]+@`), "${1}:" + redacted + "@"},
	{regexp.MustCompile(`(?i)\b((?:[a-z]+[_-])?(?:password|passwd|passphrase|pwd|secret|token|api[_-]?key))(\s*[:=]\s*|\s+is\s+)("[^"]*"|'[^']*'|[^\s,;&]+)`), "${1}${2}" + redacted},
	{regexp.MustCompile(`(?i)\b(password|passwd|pwd)(\s+)("[^"]+"|'[^']+')`), "${1}${2}" + redacted},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[a-z0-9+/._~=-]{8,}`), "${1} " + redacted},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]*`), redacted},
	{regexp.MustCompile(`\$(?:1|2[abxy]?|5|6|y|argon2[id]{1,2})\$[^\s:]{8,}`), redacted},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b|\bgh[pousr]_[A-Za-z0-9]{20,}|\bsk-[A-Za-z0-9_-]{20,}`), redacted},
	{regexp.MustCompile(`\b[0-9a-fA-F]{32}(?::[0-9a-fA-F]{32})?\b|\b[0-9a-fA-F]{40}\b|\b[0-9a-fA-F]{64}\b|\b[0-9a-fA-F]{128}\b`), redacted},
}

// Mask replaces what looks like a secret in free text. It cannot know a password written on its
// own, so the fields meant for one are dropped by name instead.
func Mask(text string) string {
	for _, rule := range secretPatterns {
		text = rule.pattern.ReplaceAllString(text, rule.replace)
	}
	return text
}

// scrubber masks free text and, in addition, every literal secret the batch itself named.
type scrubber struct {
	known  []string
	masked int
}

func (s *scrubber) learn(secret string) {
	// Shorter values would blank ordinary words.
	if secret = strings.TrimSpace(secret); len(secret) >= 4 && secret != redacted {
		s.known = append(s.known, secret)
	}
}

func (s *scrubber) clean(text string) string {
	cleaned := text
	for _, secret := range s.known {
		cleaned = strings.ReplaceAll(cleaned, secret, redacted)
	}
	cleaned = Mask(cleaned)
	if cleaned != text {
		s.masked++
	}
	return cleaned
}
