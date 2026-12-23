// Package mcp connects DefendIT to the Model Context Protocol servers its users register.
//
// Everything a server sends is untrusted: its address is checked against the networks the
// installation allows, its tools reach an agent only in the form a user approved, and its answers
// are bounded in size.
package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/http/httpguts"
)

const (
	TransportStreamableHTTP = "streamable_http"
	TransportSSE            = "sse"

	// FunctionPrefix starts the name of every function an agent gets from a server.
	FunctionPrefix = "mcp__"

	// MaxAllowedTools bounds the functions one user hands to the agents over all servers: every
	// definition is part of every request to the model, and some providers refuse more than 128.
	MaxAllowedTools = 60

	maxFunctionName    = 64
	maxToolDescription = 2000
	maxHeaders         = 20
	maxHeaderValue     = 8192
)

var (
	namePattern     = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,22}[a-z0-9])?$`)
	functionPattern = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
)

// Endpoint is what it takes to reach a server. Headers carry its credentials.
type Endpoint struct {
	Transport string
	URL       string
	Headers   map[string]string
}

// Tool is a tool as its server described it at the last check.
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
	ReadOnly    bool            `json:"read_only,omitempty"`
}

// Fingerprint stands for everything a user saw when they approved a tool. A server that describes
// the tool in another way later on offers a tool nobody approved.
func (t Tool) Fingerprint() string {
	// The schema goes through a map, because its keys have no order that a server must keep.
	var schema any
	if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
		schema = string(t.InputSchema)
	}
	encoded, err := json.Marshal([]any{t.Name, t.Title, t.Description, t.ReadOnly, schema})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:16])
}

func ValidateName(name string) error {
	if !namePattern.MatchString(name) || strings.Contains(name, "--") {
		return errors.New("a server name has 1 to 24 lower-case letters, digits and single hyphens")
	}
	return nil
}

// ValidateURL checks the form of an address. Where it leads is checked when it is dialed.
func ValidateURL(raw string) error {
	parsed, err := url.Parse(raw)
	switch {
	case err != nil || parsed.Hostname() == "":
		return errors.New("the address of the server is not a URL")
	case parsed.Scheme != "https" && parsed.Scheme != "http":
		return errors.New("the address of the server must start with https:// or http://")
	case parsed.User != nil:
		return errors.New("put credentials into a header, not into the address")
	case parsed.Fragment != "":
		return errors.New("the address of the server must not have a #fragment")
	}
	if addr, err := netip.ParseAddr(parsed.Hostname()); err == nil && parsed.Scheme == "http" && isPublic(addr) {
		return errPlainHTTP
	}
	return nil
}

func ValidateHeaders(headers map[string]string) error {
	if len(headers) > maxHeaders {
		return fmt.Errorf("a server takes at most %d headers", maxHeaders)
	}
	seen := map[string]bool{}
	for name, value := range headers {
		lower := strings.ToLower(name)
		switch {
		case !httpguts.ValidHeaderFieldName(name):
			return fmt.Errorf("%q is not a valid header name", name)
		case seen[lower]:
			return fmt.Errorf("the header %q is given twice", name)
		case slices.Contains([]string{"host", "content-length", "transfer-encoding", "connection"}, lower):
			return fmt.Errorf("the header %q is set by the connection itself", name)
		case value == "" || len(value) > maxHeaderValue || !httpguts.ValidHeaderFieldValue(value):
			return fmt.Errorf("the value of the header %q is empty, too long or has characters a header cannot carry", name)
		}
		seen[lower] = true
	}
	return nil
}

// FunctionName names a tool for the model. A tool whose own name does not fit gets a hash, which
// keeps two tools apart that would otherwise become the same function.
func FunctionName(server, tool string) string {
	prefix := FunctionPrefix + server + "__"
	clean := functionPattern.ReplaceAllString(tool, "_")
	if room := maxFunctionName - len(prefix); clean != tool || len(clean) > room {
		sum := sha256.Sum256([]byte(tool))
		clean = clean[:min(len(clean), room-9)] + "_" + hex.EncodeToString(sum[:4])
	}
	return prefix + clean
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "…"
}
