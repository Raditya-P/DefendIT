package integrity

import (
	"strings"
)

// Bounds of the block appended to a summary.
const (
	maxListedValues = 40
	maxListedBytes  = 2000
)

// SummaryHeading opens the block Missing builds.
const SummaryHeading = "Exact values from the summarized part (copy them character for character):"

// Missing lists the exact values of the replaced texts that the summary does not carry as they
// were written, those of the earlier texts in the slice first; pass the newest first. It is
// empty when nothing is missing.
func Missing(replaced []string, summary string) string {
	lower := strings.ToLower(summary)
	listed := map[Value]bool{}
	var lines []string
	size := 0

	for _, text := range replaced {
		for _, value := range Extract(text) {
			haystack := summary
			switch value.Kind {
			case KindPort, KindPath:
				continue
			case KindDomain, KindEmail, KindHash:
				haystack = lower
			}
			if listed[value] || strings.Contains(haystack, value.Text) {
				continue
			}
			listed[value] = true
			line := "- " + value.Text
			if len(lines) >= maxListedValues || size+len(line) > maxListedBytes {
				continue
			}
			lines, size = append(lines, line), size+len(line)+1
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return SummaryHeading + "\n" + strings.Join(lines, "\n")
}
