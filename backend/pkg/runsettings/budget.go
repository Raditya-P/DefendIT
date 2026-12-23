package runsettings

import (
	"fmt"
	"time"
)

// The shares of a time budget at which an agent is told about it.
const (
	BudgetWarning = 80
	BudgetSpent   = 100
)

// BudgetLevel returns the highest share that used has reached, or 0.
func BudgetLevel(used float64, budget int) int {
	switch {
	case budget <= 0:
		return 0
	case used >= float64(budget):
		return BudgetSpent
	case used*100 >= float64(budget)*BudgetWarning:
		return BudgetWarning
	default:
		return 0
	}
}

// BudgetMarker is the text by which a notice of this level is found again in a chain.
func BudgetMarker(level int) string {
	return fmt.Sprintf("[time budget of the task: %d%% used]", level)
}

// BudgetNotice is what an agent reads under the answer of a tool call.
func BudgetNotice(level, budget int) string {
	if level >= BudgetSpent {
		return fmt.Sprintf("%s The %s set for this task are used up. Nothing is interrupted: finish what you are "+
			"doing now, start nothing new, and report what you have found so far, including what is left open.",
			BudgetMarker(level), FormatDuration(budget))
	}
	return fmt.Sprintf("%s Most of the %s set for this task are used up. Concentrate on what matters most, "+
		"skip the rest, and leave time to report the results.", BudgetMarker(level), FormatDuration(budget))
}

// FormatDuration writes seconds as hours and minutes, or as seconds below a minute.
func FormatDuration(seconds int) string {
	unit := func(n int, name string) string {
		if n == 1 {
			return "1 " + name
		}
		return fmt.Sprintf("%d %ss", n, name)
	}
	if seconds < 60 {
		return unit(max(seconds, 0), "second")
	}
	d := time.Duration(seconds) * time.Second
	hours, minutes := int(d.Hours()), int(d.Minutes())%60
	switch {
	case hours == 0:
		return unit(minutes, "minute")
	case minutes == 0:
		return unit(hours, "hour")
	default:
		return unit(hours, "hour") + " " + unit(minutes, "minute")
	}
}
