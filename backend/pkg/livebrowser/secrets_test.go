package livebrowser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSecrets_Redact_RemovesAPasswordHoweverItIsEncoded(t *testing.T) {
	t.Parallel()

	var s secrets
	s.remember("t1/e2", `p@ss "w"`)
	s.remember("t1/e2", `p@ss "w"&<x>`)

	for name, text := range map[string]string{
		"plain":     `the value is p@ss "w"&<x>.`,
		"a query":   "https://t/?q=p%40ss+%22w%22%26%3Cx%3E",
		"json":      `{"a":"p@ss \"w\"\u0026\u003cx\u003e"}`,
		"html":      "p@ss &#34;w&#34;&amp;&lt;x&gt;",
		"base64":    "cEBzcyAidyImPHg+",
		"in a form": "user=a&password=p%40ss+%22w%22%26%3Cx%3E&x=1",
	} {
		got := s.redact(text)
		assert.Contains(t, got, "[hidden-password]", name)
		assert.NotContains(t, got, "p@ss", name)
		assert.NotContains(t, got, "p%40ss", name)
		assert.NotContains(t, got, "cEBzcy", name)
		assert.Equal(t, got, s.redact(got), "redacting twice: %s", name)
	}
}

func TestSecrets_Redact_HidesPasswordFieldsOnceOneWasTyped(t *testing.T) {
	t.Parallel()

	const text = `user=a&passwd=abc123&n=1 {"newPassword":"zz\"yy","user":"a"}`

	var s secrets
	assert.Equal(t, text, s.redact(text), "nothing is hidden before the user typed a password")

	s.remember("t1/e2", "typed-by-the-user")
	assert.Equal(t,
		`user=a&passwd=[hidden-password]&n=1 {"newPassword":"[hidden-password]","user":"a"}`,
		s.redact(text))
}

func TestSecrets_Remember_IgnoresWhatWouldHideHalfTheText(t *testing.T) {
	t.Parallel()

	var s secrets
	s.remember("t1/e2", "ab")

	assert.Equal(t, "about a cab", s.redact("about a cab"))
}
