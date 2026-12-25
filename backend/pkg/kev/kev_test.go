package kev

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKev_Lookup_FindsEveryListedIdOfAFreeTextField(t *testing.T) {
	log4shell := Entry{CVE: "CVE-2021-44228", Added: "2021-12-10", Due: "2021-12-24", Ransomware: true}
	shellshock := Entry{CVE: "CVE-2014-6271", Added: "2022-01-28", Due: "2022-07-28"}
	for name, tc := range map[string]struct {
		field string
		want  []Entry
	}{
		"one id":                           {"CVE-2021-44228", []Entry{log4shell}},
		"lower case and spaces":            {"  cve 2021 44228 ", []Entry{log4shell}},
		"typographic dashes":               {"CVE\u20112021\u201344228", []Entry{log4shell}},
		"underscores":                      {"cve_2021_44228", []Entry{log4shell}},
		"several ids in the order named":   {"CVE-2014-6271, CVE-2021-44228", []Entry{shellshock, log4shell}},
		"ids in a sentence":                {"Shellshock (CVE-2014-6271) and CVE-1999-0001/CVE-2021-44228.", []Entry{shellshock, log4shell}},
		"an id named twice":                {"CVE-2021-44228; cve-2021-44228", []Entry{log4shell}},
		"an id that is not listed":         {"CVE-1999-0001", nil},
		"a listed id with one digit more":  {"CVE-2021-442281", nil},
		"a listed id with one digit less":  {"CVE-2021-4422", nil},
		"a listed id behind other letters": {"XCVE-2021-44228", nil},
		"numbers without the prefix":       {"2021-44228", nil},
		"nothing":                          {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, Lookup(tc.field))
		})
	}
}

func TestKev_Snapshot_IsTheEmbeddedFile(t *testing.T) {
	shipped, err := parse(snapshot)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(shipped.entries), 1867)
	assert.GreaterOrEqual(t, shipped.released.UTC().Format("2006-01-02"), "2026-12-23")

	encoded, err := Snapshot()
	require.NoError(t, err)
	again, err := parse(encoded)
	require.NoError(t, err)
	assert.Equal(t, shipped, again)
}

func TestKev_Encode_WritesOneEntryPerLineWithTheNewestFirst(t *testing.T) {
	read, err := parse([]byte(feedOf("2026-01-02T03:04:05.5Z", 3,
		row("CVE-2020-0002", "2020-05-01", "", "Unknown"),
		row("CVE-2021-0001", "2021-06-01", "2021-06-15", "Known"),
		row("CVE-2020-0001", "2020-05-01", "2020-05-15", "Unknown"))))
	require.NoError(t, err)

	encoded, err := read.encode()

	require.NoError(t, err)
	assert.Equal(t, `{
"catalogVersion": "test",
"dateReleased": "2026-01-02T03:04:05.5Z",
"count": 3,
"vulnerabilities": [
{"cveID":"CVE-2021-0001","dateAdded":"2021-06-01","dueDate":"2021-06-15","knownRansomwareCampaignUse":"Known"},
{"cveID":"CVE-2020-0001","dateAdded":"2020-05-01","dueDate":"2020-05-15","knownRansomwareCampaignUse":"Unknown"},
{"cveID":"CVE-2020-0002","dateAdded":"2020-05-01","dueDate":"","knownRansomwareCampaignUse":"Unknown"}
]
}
`, string(encoded))
}
