package report

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEvidence_Add_FindsTheWholeValueOnly(t *testing.T) {
	for _, tt := range []struct {
		id    Identifier
		seen  []string
		other []string
	}{
		{Identifier{Kind: "ip", Value: "10.0.0.1"}, []string{"10.0.0.1", "at 10.0.0.1.", "10.0.0.1:80", "m10.0.0.1 up"}, []string{"10.0.0.12", "110.0.0.1", "10.0.0.1.5", "10x0.0.1"}},
		{Identifier{Kind: "ip", Value: "fe80::1"}, []string{"inet6 fe80::1/64"}, []string{"fe80::12", "afe80::1"}},
		{Identifier{Kind: "port", Value: "80"}, []string{"80/tcp open", "host:80", "port 80."}, []string{"8080/tcp", "80.5", "180"}},
		{Identifier{Kind: "domain", Value: "example.com"}, []string{"www.example.com", "https://EXAMPLE.com/", "example.com."}, []string{"myexample.com", "example.community", "examplexcom"}},
		{Identifier{Kind: "path", Value: "/admin"}, []string{"GET /admin HTTP/1.1", "http://h/admin/users"}, []string{"/administrator", "/admin-old"}},
		{Identifier{Kind: "cve", Value: "CVE-2021-4422"}, []string{"cve-2021-4422 found"}, []string{"CVE-2021-44228"}},
		{Identifier{Kind: "port", Value: "7"}, []string{"7/tcp open echo", "port 7", "7"}, []string{"17", "70", "7.5"}},
		{Identifier{Kind: "ip", Value: "10.0.0.9"}, []string{"10.0.0.\x1b[1;31m9\x1b[0m"}, nil},
	} {
		for _, text := range tt.seen {
			evidence := NewEvidence([]Identifier{tt.id})
			evidence.Add(text)
			assert.True(t, evidence.Complete(), "%s must be found in %q", tt.id.Value, text)
			assert.Empty(t, evidence.Unseen())
		}
		for _, text := range tt.other {
			evidence := NewEvidence([]Identifier{tt.id})
			evidence.Add(text)
			assert.Equal(t, []Identifier{tt.id}, evidence.Unseen(), "%s must not be found in %q", tt.id.Value, text)
		}
	}
}

func TestEvidence_Unseen_KeepsWhatNoTextHadInOrder(t *testing.T) {
	first, second, third := Identifier{Kind: "ip", Value: "10.0.0.5"}, Identifier{Kind: "ip", Value: "10.0.0.6"}, Identifier{Kind: "domain", Value: "example.com"}
	evidence := NewEvidence([]Identifier{first, second, third})

	evidence.Add("10.0.0.6 is up")
	evidence.Add(strings.Repeat("10.0.0.55 ", 3))

	assert.False(t, evidence.Complete())
	assert.Equal(t, []Identifier{first, third}, evidence.Unseen())
}

func TestEvidence_Unseen_IsAnEmptyListWhenAllWereSeen(t *testing.T) {
	assert.Equal(t, []Identifier{}, NewEvidence(nil).Unseen())
}
