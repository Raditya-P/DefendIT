// Package kev tells which CVE ids are in CISA's catalog of known exploited vulnerabilities. It
// carries a snapshot of the catalog and replaces it in memory with the newest one it can download.
package kev

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:generate go run generate.go

//go:embed catalog.json
var snapshot []byte

// Entry is what the catalog says about one CVE id. An id without an entry is not known to be
// unexploited: the catalog lists only what CISA has evidence for.
type Entry struct {
	CVE string `json:"cve"`
	// Added is the day CISA listed the id, as 2006-01-02.
	Added string `json:"added"`
	// Due is the day by which United States federal agencies have to fix it, as 2006-01-02.
	Due string `json:"due"`
	// Ransomware is true for known use in ransomware campaigns; false means CISA knows of none.
	Ransomware bool `json:"ransomware"`
}

type catalog struct {
	version  string
	released time.Time
	entries  map[string]Entry
}

// store holds the catalog in use. Readers never wait for a download.
type store struct{ current atomic.Pointer[catalog] }

var installed = sync.OnceValue(func() *store {
	shipped, err := parse(snapshot)
	if err != nil {
		panic(fmt.Errorf("the embedded catalog of known exploited vulnerabilities is broken: %w", err))
	}
	s := &store{}
	s.current.Store(shipped)
	return s
})

// Lookup returns the entries of the CVE ids named in field, each once and in the order they are
// named. The field is free text: several ids, lower case and odd separators are understood.
func Lookup(field string) []Entry { return installed().lookup(field) }

func (s *store) lookup(field string) []Entry {
	listed := s.current.Load().entries
	var found []Entry
	for _, id := range identifiers(field) {
		if entry, ok := listed[id]; ok {
			found = append(found, entry)
		}
	}
	return found
}

// Models also write the hyphens as spaces, underscores or typographic dashes.
var identifier = regexp.MustCompile(`(?i)\bCVE[\s_\x{2010}-\x{2015}\x{2212}-]*(\d{4})[\s_\x{2010}-\x{2015}\x{2212}-]+(\d{4,19})\b`)

func identifiers(field string) []string {
	var ids []string
	for _, match := range identifier.FindAllStringSubmatch(field, -1) {
		if id := "CVE-" + match[1] + "-" + match[2]; !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// feed is the part of CISA's file that is read. The snapshot keeps this form, so that it goes
// through the same checks as a download.
type feed struct {
	Version         string   `json:"catalogVersion"`
	Released        string   `json:"dateReleased"`
	Count           int      `json:"count"`
	Vulnerabilities []record `json:"vulnerabilities"`
}

type record struct {
	CVE        string `json:"cveID"`
	Added      string `json:"dateAdded"`
	Due        string `json:"dueDate"`
	Ransomware string `json:"knownRansomwareCampaignUse"`
}

const (
	ransomwareKnown   = "Known"
	ransomwareUnknown = "Unknown"
)

var canonical = regexp.MustCompile(`^CVE-\d{4}-\d{4,19}$`)

func parse(data []byte) (*catalog, error) {
	var in feed
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, fmt.Errorf("it cannot be read: %w", err)
	}
	released, err := time.Parse(time.RFC3339, in.Released)
	if err != nil {
		return nil, fmt.Errorf("its release date cannot be read: %w", err)
	}
	switch {
	case in.Version == "":
		return nil, errors.New("it names no version")
	case len(in.Vulnerabilities) == 0:
		return nil, errors.New("it lists nothing")
	case in.Count != len(in.Vulnerabilities):
		return nil, fmt.Errorf("it announces %d entries and holds %d", in.Count, len(in.Vulnerabilities))
	}

	entries := make(map[string]Entry, len(in.Vulnerabilities))
	for _, r := range in.Vulnerabilities {
		if !canonical.MatchString(r.CVE) {
			return nil, fmt.Errorf("%.40q is not a CVE id", r.CVE)
		}
		if _, ok := entries[r.CVE]; ok {
			return nil, fmt.Errorf("it lists %s twice", r.CVE)
		}
		if _, err := time.Parse(time.DateOnly, r.Added); err != nil {
			return nil, fmt.Errorf("the date %s was added cannot be read: %w", r.CVE, err)
		}
		if _, err := time.Parse(time.DateOnly, r.Due); r.Due != "" && err != nil {
			return nil, fmt.Errorf("the due date of %s cannot be read: %w", r.CVE, err)
		}
		entries[r.CVE] = Entry{CVE: r.CVE, Added: r.Added, Due: r.Due, Ransomware: r.Ransomware == ransomwareKnown}
	}
	return &catalog{version: in.Version, released: released, entries: entries}, nil
}

// Snapshot is the catalog in use in the form of the embedded file: one entry per line, the newest
// first, so that an update of the file shows what was listed.
func Snapshot() ([]byte, error) { return installed().current.Load().encode() }

func (c *catalog) encode() ([]byte, error) {
	listed := make([]Entry, 0, len(c.entries))
	for _, entry := range c.entries {
		listed = append(listed, entry)
	}
	slices.SortFunc(listed, func(a, b Entry) int {
		if order := strings.Compare(b.Added, a.Added); order != 0 {
			return order
		}
		return strings.Compare(a.CVE, b.CVE)
	})

	var out strings.Builder
	fmt.Fprintf(&out, "{\n\"catalogVersion\": %q,\n\"dateReleased\": %q,\n\"count\": %d,\n\"vulnerabilities\": [\n",
		c.version, c.released.Format(time.RFC3339Nano), len(listed))
	for i, entry := range listed {
		row := record{CVE: entry.CVE, Added: entry.Added, Due: entry.Due, Ransomware: ransomwareUnknown}
		if entry.Ransomware {
			row.Ransomware = ransomwareKnown
		}
		line, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("failed to encode %s: %w", entry.CVE, err)
		}
		out.Write(line)
		if i < len(listed)-1 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
	}
	out.WriteString("]\n}\n")
	return []byte(out.String()), nil
}
