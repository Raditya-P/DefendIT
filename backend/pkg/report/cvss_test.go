package report

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The scores are the ones the CVSS 3.1 examples and the NVD publish for these vectors.
func TestCVSS_ScoreCVSS_GivesThePublishedBaseScore(t *testing.T) {
	for vector, want := range map[string]float64{
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:H/I:H/A:H":          10.0,
		"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:C/C:H/I:H/A:H":          9.9,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H":          9.8,
		"CVSS:3.1/AV:N/AC:L/PR:H/UI:N/S:C/C:H/I:H/A:H":          9.1,
		"CVSS:3.0/AV:L/AC:L/PR:L/UI:N/S:U/C:H/I:H/A:H":          7.8,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N":          7.5,
		"CVSS:3.1/AV:N/AC:L/PR:H/UI:N/S:U/C:H/I:H/A:H":          7.2,
		"CVSS:3.1/AV:P/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H":          6.8,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N":          6.1,
		"CVSS:3.1/AV:N/AC:L/PR:L/UI:R/S:C/C:L/I:L/A:N":          5.4,
		"CVSS:3.1/AV:N/AC:H/PR:N/UI:R/S:U/C:L/I:N/A:N":          3.1,
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N":          0,
		"cvss:3.1/av:n/ac:l/pr:n/ui:n/s:u/c:h/i:h/a:h/e:p/rl:o": 9.8,
	} {
		got, err := ScoreCVSS(vector)
		require.NoError(t, err, vector)
		assert.Equal(t, want, got, vector)
	}
}

func TestCVSS_ScoreCVSS_RefusesWhatItCannotScore(t *testing.T) {
	for name, tt := range map[string]struct{ vector, reason string }{
		"another version":  {"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N", "only CVSS 3.0 and 3.1"},
		"no version":       {"AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "only CVSS 3.0 and 3.1"},
		"empty":            {"", "only CVSS 3.0 and 3.1"},
		"a missing metric": {"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H", "no A metric"},
		"an unknown value": {"CVSS:3.1/AV:X/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "AV has no value"},
		"a repeated one":   {"CVSS:3.1/AV:N/AV:L/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "AV is given twice"},
		"no separator":     {"CVSS:3.1/AVN", "malformed CVSS metric"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ScoreCVSS(tt.vector)
			require.ErrorContains(t, err, tt.reason)
			assert.Equal(t, tt.reason == "only CVSS 3.0 and 3.1", errors.Is(err, ErrUnsupportedVector))
		})
	}
}

func TestCVSS_SeverityForScore_ChangesAtThePublishedBounds(t *testing.T) {
	for score, want := range map[float64]string{
		10: "critical", 9.0: "critical", 8.9: "high", 7.0: "high", 6.9: "medium", 4.0: "medium", 3.9: "low", 0.1: "low", 0: "info",
	} {
		assert.Equal(t, want, string(SeverityForScore(score)), "score %.1f", score)
	}
}
