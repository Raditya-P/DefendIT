package runsettings

import (
	"defendit/pkg/csum"
	"defendit/pkg/database"
)

// Summarizers returns one summarizer per context preset. base is what the configuration gives and
// is the balanced preset; compact keeps half as much of every limit, extended twice as much.
func Summarizers(base csum.SummarizerConfig) map[database.ContextPreset]csum.Summarizer {
	return map[database.ContextPreset]csum.Summarizer{
		database.ContextPresetCompact:  csum.NewSummarizer(PresetConfig(base, database.ContextPresetCompact)),
		database.ContextPresetBalanced: csum.NewSummarizer(base),
		database.ContextPresetExtended: csum.NewSummarizer(PresetConfig(base, database.ContextPresetExtended)),
	}
}

func PresetConfig(base csum.SummarizerConfig, preset database.ContextPreset) csum.SummarizerConfig {
	var scale func(int) int
	switch preset {
	case database.ContextPresetCompact:
		scale = func(n int) int { return max(n/2, 1) }
	case database.ContextPresetExtended:
		scale = func(n int) int { return n * 2 }
	default:
		return base
	}
	// A limit left at zero stands for the built-in one, which has to be scaled too.
	config := base.WithDefaults()
	config.LastSecBytes = scale(config.LastSecBytes)
	config.MaxBPBytes = scale(config.MaxBPBytes)
	config.MaxQASections = scale(config.MaxQASections)
	config.MaxQABytes = scale(config.MaxQABytes)
	config.KeepQASections = scale(config.KeepQASections)
	return config
}
