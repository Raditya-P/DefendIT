// Package integrity finds the exact values a penetration test acts on and tells when one is
// about to be used in a form that differs slightly from the one the engagement has seen.
package integrity

import (
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

type Kind string

const (
	KindIP     Kind = "ip"
	KindCIDR   Kind = "cidr"
	KindDomain Kind = "domain"
	KindURL    Kind = "url"
	KindEmail  Kind = "email"
	KindHash   Kind = "hash"
	KindToken  Kind = "token"
	// KindUserPass is a "user:password" pair.
	KindUserPass Kind = "userpass"
	KindCVE      Kind = "cve"
	KindPort     Kind = "port"
	KindPath     Kind = "path"
)

// Value is one exact value found in a text, normalized: domains, e-mail addresses and hashes in
// lower case, CVE ids in upper case, everything else as written.
type Value struct {
	Kind Kind
	Text string
}

// maxScanBytes bounds one scan; a longer text is read from both ends.
const maxScanBytes = 1 << 20

var (
	urlPattern    = regexp.MustCompile("(?i)\\bhttps?://[^\\s<>\"'`|\\\\)\\]}]+")
	emailPattern  = regexp.MustCompile(`(?i)\b[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}\b`)
	ipPattern     = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?:/\d{1,2})?\b`)
	ipv6Pattern   = regexp.MustCompile(`(?i)(?:^|[^0-9a-z:])([0-9a-f]{1,4}:(?:[0-9a-f]{0,4}:){1,6}[0-9a-f]{1,4})(?:$|[^0-9a-z:])`)
	cvePattern    = regexp.MustCompile(`(?i)\bCVE-\d{4}-\d{4,}\b`)
	hashPattern   = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{128}|[0-9a-f]{64}|[0-9a-f]{40}|[0-9a-f]{32})\b`)
	portPattern   = regexp.MustCompile(`(?i)\bports?\s+(\d{1,5})\b|\b(\d{1,5})/(?:tcp|udp)\b`)
	domainPattern = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}\b`)

	hexRunPattern = regexp.MustCompile(`(?i)\b[0-9a-f]{20,128}\b`)
	tokenPattern  = regexp.MustCompile(`[A-Za-z0-9_+=-]{16,}(?:\.[A-Za-z0-9_+=-]{4,}){0,2}`)
	cryptPattern  = regexp.MustCompile(`\$(?:2[abxy]\$\d\d\$[./A-Za-z0-9]{53}|[156y]\$[./A-Za-z0-9$=,]{20,})`)
	ansiPattern   = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

	userPassPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?:^|\s)(?:-u|--user)[ =]+['"]?([^\s:'"$]+):([^\s'"]+)`),
		regexp.MustCompile(`(?:^|\s)-U[ =]+['"]?([^\s%'"$]+)%([^\s'"]+)`),
		regexp.MustCompile(`(?i)\blogin:\s*(\S+)\s+password:\s*(\S+)`),
		regexp.MustCompile(`(?i)\b(?:username|user|login)\s*[:=]\s*([^\s,;'"<>]+)[\s,;]+(?:password|passwd|pass|pwd)\s*[:=]\s*([^\s,;'"<>]+)`),
		regexp.MustCompile(`(?i)\b(?:[a-z][a-z0-9+.-]*)://([^\s/:@'"$]+):([^\s/@'"$]+)@`),
		regexp.MustCompile(`(?:^|\s)[A-Za-z0-9_.-]+/([A-Za-z0-9_.$-]+):([^\s@'"]+)@[A-Za-z0-9]`),
	}
	sshpassPattern = regexp.MustCompile(`\bsshpass\s+-p\s*(?:'([^']+)'|"([^"$]+)"|([^\s'"$]+))[^\n]*?\b([A-Za-z0-9_.-]+)@`)
)

// Suffixes no registry lists, common in the networks that get tested.
var privateSuffixes = []string{"local", "internal", "corp", "lan", "home", "intranet", "htb", "test", "localdomain"}

// Country domains that are far more often the extension of a file.
var fileSuffixes = []string{"py", "sh", "md", "pl", "rs", "zip", "so", "cc", "ps", "mov", "ai", "id"}

var tokenPrefixes = []string{"sk-", "ghp_", "gho_", "ghs_", "github_pat_", "glpat-", "xoxb-", "xoxp-", "AKIA", "ASIA", "AIza", "eyJ"}

// Extract returns the distinct values of text, grouped by kind in the order URLs' parts, e-mail
// addresses, addresses, CVE ids, hashes, ports, domains, whole URLs, tokens and credentials.
// A URL also yields its host and path on their own: a report may join the two correctly
// although no tool ever printed them joined.
func Extract(text string) []Value {
	text = clip(text)
	if strings.ContainsRune(text, '\x1b') {
		text = ansiPattern.ReplaceAllString(text, "")
	}
	c := &collector{seen: map[Value]bool{}}
	var urls []string

	rest := urlPattern.ReplaceAllStringFunc(text, func(raw string) string {
		trimmed := strings.TrimRight(raw, ".,;:!?*_")
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Hostname() == "" {
			return raw
		}
		urls = append(urls, trimmed)
		c.host(parsed.Hostname())
		if port := parsed.Port(); port != "" {
			c.add(KindPort, port)
		}
		if path := strings.TrimRight(parsed.EscapedPath(), "/"); len(path) > 1 {
			c.add(KindPath, path)
		}
		return " "
	})
	rest = emailPattern.ReplaceAllStringFunc(rest, func(value string) string {
		c.add(KindEmail, strings.ToLower(value))
		return " "
	})
	for _, value := range ipPattern.FindAllString(rest, -1) {
		c.address(value)
	}
	for _, match := range ipv6Pattern.FindAllStringSubmatch(rest, -1) {
		if _, err := netip.ParseAddr(match[1]); err == nil {
			c.add(KindIP, strings.ToLower(match[1]))
		}
	}
	for _, value := range cvePattern.FindAllString(rest, -1) {
		c.add(KindCVE, strings.ToUpper(value))
	}
	for _, value := range hashPattern.FindAllString(rest, -1) {
		c.add(KindHash, strings.ToLower(value))
	}
	for _, match := range portPattern.FindAllStringSubmatch(rest, -1) {
		c.add(KindPort, match[1]+match[2])
	}
	for _, value := range domainPattern.FindAllString(rest, -1) {
		if isDomain(value) {
			c.add(KindDomain, strings.ToLower(value))
		}
	}

	for _, value := range urls {
		c.add(KindURL, value)
	}
	c.secrets(text)

	return c.found
}

type collector struct {
	seen  map[Value]bool
	found []Value
}

func (c *collector) add(kind Kind, text string) {
	if value := (Value{Kind: kind, Text: text}); !c.seen[value] {
		c.seen[value] = true
		c.found = append(c.found, value)
	}
}

func (c *collector) address(value string) {
	base, _, isPrefix := strings.Cut(value, "/")
	if _, err := netip.ParseAddr(base); err != nil {
		return
	}
	if isPrefix {
		c.add(KindCIDR, value)
		return
	}
	c.add(KindIP, value)
}

func (c *collector) host(host string) {
	if _, err := netip.ParseAddr(host); err == nil {
		c.add(KindIP, strings.ToLower(host))
		return
	}
	c.add(KindDomain, strings.ToLower(host))
}

func (c *collector) secrets(text string) {
	for _, value := range hexRunPattern.FindAllString(text, -1) {
		if distinctBytes(value) >= 8 {
			c.add(KindHash, strings.ToLower(value))
		}
	}
	for _, value := range cryptPattern.FindAllString(text, -1) {
		c.add(KindToken, value)
	}
	for _, value := range tokenPattern.FindAllString(text, -1) {
		if isToken(value) {
			c.add(KindToken, value)
		}
	}
	for _, pattern := range userPassPatterns {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			c.userPass(match[1], match[2])
		}
	}
	for _, match := range sshpassPattern.FindAllStringSubmatch(text, -1) {
		c.userPass(match[4], match[1]+match[2]+match[3])
	}
}

func (c *collector) userPass(user, password string) {
	password = strings.TrimRight(password, ".,;)")
	if user != "" && len(password) >= 3 {
		c.add(KindUserPass, user+":"+password)
	}
}

func isToken(value string) bool {
	if distinctBytes(value) < 10 {
		return false
	}
	for _, prefix := range tokenPrefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	var upper, lower, digits int
	for _, r := range value {
		switch {
		case r >= 'A' && r <= 'Z':
			upper++
		case r >= 'a' && r <= 'z':
			lower++
		case r >= '0' && r <= '9':
			digits++
		}
	}
	return len(value) >= 20 && upper >= 2 && lower >= 2 && digits >= 3
}

func distinctBytes(value string) int {
	var seen [256]bool
	count := 0
	for i := 0; i < len(value); i++ {
		if !seen[value[i]] {
			seen[value[i]] = true
			count++
		}
	}
	return count
}

func clip(text string) string {
	if len(text) <= maxScanBytes {
		return text
	}
	return text[:maxScanBytes/2] + "\n" + text[len(text)-maxScanBytes/2:]
}

func isDomain(value string) bool {
	value = strings.ToLower(value)
	labels := strings.Split(value, ".")
	last := labels[len(labels)-1]
	if slices.Contains(privateSuffixes, last) {
		return true
	}
	if len(labels) == 2 && slices.Contains(fileSuffixes, last) {
		return false
	}
	suffix, listed := publicsuffix.PublicSuffix(value)
	return listed && suffix != value
}
