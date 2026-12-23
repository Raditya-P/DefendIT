package runsettings

import (
	"testing"

	"defendit/pkg/csum"

	"github.com/stretchr/testify/assert"
)

func TestPresets_PresetConfig_HalvesOrDoublesEveryLimit(t *testing.T) {
	base := csum.SummarizerConfig{
		LastSecBytes: 50000, MaxBPBytes: 16000, MaxQASections: 10, MaxQABytes: 64000, KeepQASections: 1,
		UseQA: true,
	}
	limits := func(c csum.SummarizerConfig) []int {
		return []int{c.LastSecBytes, c.MaxBPBytes, c.MaxQASections, c.MaxQABytes, c.KeepQASections}
	}

	assert.Equal(t, []int{25000, 8000, 5, 32000, 1}, limits(PresetConfig(base, "compact")))
	assert.Equal(t, []int{100000, 32000, 20, 128000, 2}, limits(PresetConfig(base, "extended")))
	assert.Equal(t, base, PresetConfig(base, "balanced"))
	assert.True(t, PresetConfig(base, "compact").UseQA)
}
