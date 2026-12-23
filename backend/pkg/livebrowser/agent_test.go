package livebrowser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgent_Window_CutsOnRunesAndSaysHowToReadOn(t *testing.T) {
	t.Parallel()

	part, more := window("ab€cd", 0, 4)
	assert.Equal(t, "ab", part)
	assert.Contains(t, more, "offset 2")

	part, more = window("ab€cd", 3, 10)
	assert.Equal(t, "cd", part)
	assert.Empty(t, more)

	part, more = window("abc", 99, 10)
	assert.Empty(t, part)
	assert.Empty(t, more)

	part, _ = window("abc", -5, 2)
	assert.Equal(t, "ab", part)
}

func TestAgent_CompleteAddress_AddsOnlyAMissingScheme(t *testing.T) {
	t.Parallel()

	for typed, want := range map[string]string{
		"10.0.0.1":             "http://10.0.0.1",
		" example.com/a?b=1 ":  "http://example.com/a?b=1",
		"localhost:8080":       "http://localhost:8080",
		"https://example.com/": "https://example.com/",
		"about:blank":          "about:blank",
		"file:/etc/passwd":     "file:/etc/passwd",
		"JavaScript:alert(1)":  "JavaScript:alert(1)",
	} {
		assert.Equal(t, want, completeAddress(typed), typed)
	}
}

func TestAgent_ParseKey_ReadsChords(t *testing.T) {
	t.Parallel()

	got, err := parseKey("Control+Shift+a")
	require.NoError(t, err)
	assert.Equal(t, keyEvent{Key: "a", Text: "a", Modifiers: 10}, got)

	got, err = parseKey("Enter")
	require.NoError(t, err)
	assert.Equal(t, keyEvent{Key: "Enter", Code: "Enter", Text: "\r", KeyCode: 13}, got)

	for _, chord := range []string{"Hyper+a", "Entr", ""} {
		_, err := parseKey(chord)
		assert.Error(t, err, chord)
	}
}

func TestAgent_ClipText_MarksWhatItCut(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "abc", clipText("abc", 3))
	assert.Equal(t, "abc…", clipText("abcd", 3))
	assert.Equal(t, strings.Repeat("a", 2), clipText("a\xffa", 5))
}
