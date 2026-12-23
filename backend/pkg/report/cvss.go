package report

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Severity is the qualitative rating of a finding, worst first in severityOrder.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
	SeverityInfo     Severity = "info"
)

var severityOrder = []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityInfo}

func (s Severity) Valid() bool {
	return s.rank() < len(severityOrder)
}

func (s Severity) rank() int {
	for i, severity := range severityOrder {
		if s == severity {
			return i
		}
	}
	return len(severityOrder)
}

func (s Severity) title() string {
	if s == SeverityInfo {
		return "Informational"
	}
	if s == "" {
		return "Unrated"
	}
	return strings.ToUpper(string(s[:1])) + string(s[1:])
}

// ErrUnsupportedVector marks a CVSS version this package cannot score.
var ErrUnsupportedVector = errors.New("only CVSS 3.0 and 3.1 vectors can be scored")

// SeverityForScore maps a CVSS score to its rating on the scale FIRST publishes.
func SeverityForScore(score float64) Severity {
	switch {
	case score >= 9.0:
		return SeverityCritical
	case score >= 7.0:
		return SeverityHigh
	case score >= 4.0:
		return SeverityMedium
	case score > 0:
		return SeverityLow
	default:
		return SeverityInfo
	}
}

var cvssWeights = map[string]map[string]float64{
	"AV": {"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2},
	"AC": {"L": 0.77, "H": 0.44},
	"PR": {"N": 0.85, "L": 0.62, "H": 0.27},
	"UI": {"N": 0.85, "R": 0.62},
	"S":  {"U": 0, "C": 0},
	"C":  {"H": 0.56, "L": 0.22, "N": 0},
	"I":  {"H": 0.56, "L": 0.22, "N": 0},
	"A":  {"H": 0.56, "L": 0.22, "N": 0},
}

var cvssBaseMetrics = []string{"AV", "AC", "PR", "UI", "S", "C", "I", "A"}

// ScoreCVSS returns the base score of a CVSS 3.x vector. Temporal and environmental
// metrics are accepted and ignored: the score is the base score alone.
func ScoreCVSS(vector string) (float64, error) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(vector)), "/")
	if parts[0] != "CVSS:3.0" && parts[0] != "CVSS:3.1" {
		return 0, fmt.Errorf("%w: %q", ErrUnsupportedVector, vector)
	}

	metrics := make(map[string]string, len(parts))
	for _, part := range parts[1:] {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			return 0, fmt.Errorf("malformed CVSS metric %q", part)
		}
		if _, repeated := metrics[name]; repeated {
			return 0, fmt.Errorf("CVSS metric %s is given twice", name)
		}
		metrics[name] = value
	}

	weight := make(map[string]float64, len(cvssBaseMetrics))
	for _, name := range cvssBaseMetrics {
		value, given := metrics[name]
		if !given {
			return 0, fmt.Errorf("CVSS vector has no %s metric", name)
		}
		w, known := cvssWeights[name][value]
		if !known {
			return 0, fmt.Errorf("CVSS metric %s has no value %q", name, value)
		}
		weight[name] = w
	}

	changed := metrics["S"] == "C"
	if changed {
		switch metrics["PR"] {
		case "L":
			weight["PR"] = 0.68
		case "H":
			weight["PR"] = 0.5
		}
	}

	iss := 1 - (1-weight["C"])*(1-weight["I"])*(1-weight["A"])
	impact := 6.42 * iss
	if changed {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	if impact <= 0 {
		return 0, nil
	}

	total := impact + 8.22*weight["AV"]*weight["AC"]*weight["PR"]*weight["UI"]
	if changed {
		total *= 1.08
	}

	return roundUp(math.Min(total, 10)), nil
}

// roundUp is the Roundup function of the 3.1 specification. It works on integers
// because a plain ceiling turns 4.000000001 into 4.1.
func roundUp(value float64) float64 {
	scaled := int(math.Round(value * 100000))
	if scaled%10000 == 0 {
		return float64(scaled) / 100000
	}
	return float64(scaled/10000+1) / 10
}
