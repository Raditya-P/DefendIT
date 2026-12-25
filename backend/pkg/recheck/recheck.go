// Package recheck reproduces a recorded weakness without a model: it builds the requests of a check,
// reads the raw answers and decides by fixed rules. It sends nothing itself.
package recheck

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"defendit/pkg/attack"
)

type Check string

const (
	OpenRedirect    Check = "open_redirect"
	ScriptInjection Check = "script_injection"
	PathTraversal   Check = "path_traversal"
	SQLError        Check = "sql_error"
)

const (
	maxAddress   = 2000
	maxParameter = 200
)

// Plan is the fixed list of requests of one check.
type Plan struct {
	// Baseline is the address with a harmless value. Probes are sent in order until one reproduces
	// the weakness.
	Baseline string
	Probes   []string

	rule   rule
	marker string
}

// NewToken returns a random word that is valid in a host name, a path and a script. As the marker
// of a plan it is seen by the tested server; as the boundary of a transfer it must be another one.
func NewToken() string {
	random := make([]byte, 12)
	_, _ = rand.Read(random)
	return "r" + hex.EncodeToString(random)
}

// NewPlan builds the requests that test parameter in the query of address. The address must lie on
// the target the finding names; an error says, in words for an agent, what is wrong.
func NewPlan(check Check, target, address, parameter, marker string) (Plan, error) {
	rule, ok := rules[check]
	if !ok {
		return Plan{}, fmt.Errorf("%q is none of the checks", string(check))
	}
	if parameter == "" || len(parameter) > maxParameter {
		return Plan{}, errors.New("parameter must name one parameter of the query")
	}
	base, err := parseAddress(address)
	if err != nil {
		return Plan{}, err
	}
	if !covers(target, base) {
		return Plan{}, errors.New("url is not on the target of the finding: host, port and page must be those it names")
	}
	query, err := url.ParseQuery(base.RawQuery)
	if err != nil {
		return Plan{}, errors.New("the query of url cannot be read")
	}

	value := query.Get(parameter)
	if !plainValue.MatchString(value) {
		value = "1"
	}
	with := func(value string) string {
		query.Set(parameter, value)
		request := *base
		request.RawQuery = query.Encode()
		return request.String()
	}

	plan := Plan{Baseline: with(rule.baseline(value, marker)), rule: rule, marker: marker}
	for _, probe := range rule.probes(value, marker) {
		plan.Probes = append(plan.Probes, with(probe))
	}
	return plan, nil
}

// Proof says what the rule accepts as proof.
func (p Plan) Proof() string { return p.rule.proof }

var plainValue = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var webPorts = map[string]int{"http": 80, "https": 443, "ws": 80, "wss": 443}

// parseAddress puts the address together anew from its checked parts, so that no reader of it can
// see another host in it than the one that was compared with the target.
func parseAddress(address string) (*url.URL, error) {
	if len(address) > maxAddress {
		return nil, fmt.Errorf("url must not exceed %d characters", maxAddress)
	}
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("url must be a full http or https address")
	}
	if parsed.User != nil {
		return nil, errors.New("url must not hold a user name or a password")
	}
	host, ok := attack.NormalizeHost(parsed.Hostname())
	port, known := portOf(parsed)
	if !ok || !known || strings.Contains(host, "%") {
		return nil, errors.New("url has no valid host and port")
	}

	authority := host
	switch {
	case port != webPorts[parsed.Scheme]:
		authority = net.JoinHostPort(host, strconv.Itoa(port))
	case strings.Contains(host, ":"):
		authority = "[" + host + "]"
	}
	return &url.URL{
		Scheme: parsed.Scheme, Host: authority,
		Path: parsed.Path, RawPath: parsed.RawPath, RawQuery: parsed.RawQuery,
	}, nil
}

// portOf is the port an address names, or that of its scheme.
func portOf(address *url.URL) (int, bool) {
	if address.Port() == "" {
		port, ok := webPorts[address.Scheme]
		return port, ok
	}
	port, err := strconv.Atoi(address.Port())
	return port, err == nil && port > 0 && port <= 65535
}

// covers reports whether address lies on the target of a finding: a URL, host:port or a host, each
// possibly followed by a remark. A host alone stands for the default ports, and a URL with a path
// for that page and what is under it.
func covers(target string, address *url.URL) bool {
	words := strings.Fields(target)
	if len(words) == 0 {
		return false
	}
	name := strings.TrimRight(words[0], ",;")
	isURL := strings.Contains(name, "://")
	if !isURL {
		if ip, err := netip.ParseAddr(name); err == nil && ip.Is6() {
			name = "[" + name + "]"
		}
		name = "//" + name
	}
	asset, err := url.Parse(name)
	if err != nil {
		return false
	}
	if host, ok := attack.NormalizeHost(asset.Hostname()); !ok || host != address.Hostname() {
		return false
	}

	if !isURL && asset.Port() == "" {
		asset.Scheme = address.Scheme
	}
	want, known := portOf(asset)
	if port, ok := portOf(address); !known || !ok || port != want {
		return false
	}

	page := strings.TrimSuffix(asset.Path, "/")
	if !isURL || page == "" {
		return true
	}
	return strings.HasPrefix(path.Clean(address.Path)+"/", path.Clean(page)+"/")
}
