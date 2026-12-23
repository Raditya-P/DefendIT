package integrity

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSummary_Missing_ListsWhatTheSummaryLostNewestFirst(t *testing.T) {
	got := Missing(
		[]string{"found 10.0.0.9 on port 22", "target 10.0.0.5 hash 5f4dcc3b5aa765d61d8327deb882cf99 and Example.com"},
		"Scanned 10.0.0.5 and example.com; hash 5f4dcc3b...",
	)

	assert.Equal(t, SummaryHeading+"\n- 10.0.0.9\n- 5f4dcc3b5aa765d61d8327deb882cf99", got)
}

func TestSummary_Missing_IsEmptyWhenNothingIsLost(t *testing.T) {
	assert.Empty(t, Missing([]string{"10.0.0.5"}, "the host 10.0.0.5"))
}

func TestSummary_Missing_IsBounded(t *testing.T) {
	var text strings.Builder
	for i := range 500 {
		fmt.Fprintf(&text, "host-%d.acme-logistics.com ", i)
	}

	got := Missing([]string{text.String()}, "")

	assert.Equal(t, 41, len(strings.Split(got, "\n")))
	assert.Less(t, len(got), 2200)
}
