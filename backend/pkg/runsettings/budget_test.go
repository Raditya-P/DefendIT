package runsettings

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBudget_BudgetLevel_ReportsTheShareReached(t *testing.T) {
	tests := []struct {
		name   string
		used   float64
		budget int
		want   int
	}{
		{name: "just below the warning", used: 79.9, budget: 100, want: 0},
		{name: "at the warning", used: 80, budget: 100, want: 80},
		{name: "just below the end", used: 99.9, budget: 100, want: 80},
		{name: "at the end", used: 100, budget: 100, want: 100},
		{name: "past the end", used: 500, budget: 100, want: 100},
		{name: "no budget", used: 500, budget: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, BudgetLevel(tt.used, tt.budget))
		})
	}
}

func TestBudget_FormatDuration_WritesHoursAndMinutes(t *testing.T) {
	for seconds, want := range map[int]string{
		-5: "0 seconds", 45: "45 seconds", 1800: "30 minutes",
		10800: "3 hours", 9000: "2 hours 30 minutes",
		1: "1 second", 60: "1 minute", 3660: "1 hour 1 minute",
	} {
		assert.Equal(t, want, FormatDuration(seconds), "%d seconds", seconds)
	}
}
