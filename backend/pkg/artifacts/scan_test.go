package artifacts

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScan_RelativeName_RefusesWhatCouldLeaveTheFolder(t *testing.T) {
	for _, hostile := range []string{
		"../etc/passwd", "./a/../../b", "/etc/passwd", "a//b", "a/./b", "", `a\..\b`, " a", "a ", "a\x01b", "a\xffb",
		strings.Repeat("x", 256),
	} {
		_, reason := relativeName(hostile)
		assert.NotEmpty(t, reason, "%q was taken", hostile)
	}

	rel, reason := relativeName("./dir/a file.txt")
	assert.Empty(t, reason)
	assert.Equal(t, "dir/a file.txt", rel)
}

func TestScan_ParseScan_IgnoresForgedAndBrokenLines(t *testing.T) {
	listing := parseScan([]byte("F|3|100|644|a|b|./ok\nF|x|100|644|a|b|./no\nF|-1|100|644|a|b|./neg\nnoise\nF|3|100|644|a|b|../up\n"))

	assert.Equal(t, []found{{rel: "ok", size: 3, modTime: 100, mode: 0o644, stamp: "3|a|b"}}, listing.files)
	assert.Equal(t, []Skipped{{Path: "../up", Size: 3, Reason: "its name cannot be stored"}}, listing.skipped)
}
