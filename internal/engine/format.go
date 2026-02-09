package engine

import "github.com/iota-uz/warroom/internal/config"

// DebateStructure defines the round-level configuration of a debate.
// Different implementations enable different debate protocols
// (e.g. fewer rounds, different speaking orders, custom phases).
type DebateStructure interface {
	// RoundCount returns the total number of rounds (e.g. 6 for standard debate).
	RoundCount() int
	// RoundName returns the display name for a round (e.g. "RESEARCH", "PITCH").
	RoundName(round int) string
	// SpeakingOrder returns the ordered list of model keys for a round.
	SpeakingOrder(round int) []string
	// MaxTokens returns the max tokens for a model call in the given round.
	MaxTokens(round int) int
	// UseTools returns whether tools should be enabled for the given round.
	UseTools(round int) bool
}

// ModelRegistry defines the model configuration for a debate.
// Separate from DebateStructure so code that only needs round info
// doesn't depend on model-specific details.
type ModelRegistry interface {
	// DebaterKeys returns the canonical list of debater model keys.
	DebaterKeys() []string
	// ModelID returns the LLM model identifier for a model key.
	ModelID(key string) string
	// ModelColor returns the display color code for a model key.
	ModelColor(key string) string
	// ModeratorModelID returns the model ID used for moderation and summaries.
	ModeratorModelID() string
	// SummarizerModelID returns the model ID used for round summaries.
	SummarizerModelID() string
}

// Format composes DebateStructure and ModelRegistry into a single interface.
// The Engine requires a full Format; components that only need round info
// can accept DebateStructure, and those that only need model config
// can accept ModelRegistry.
type Format interface {
	DebateStructure
	ModelRegistry
}

// DefaultFormat implements Format using the standard 6-round debate protocol
// backed by the config package.
type DefaultFormat struct{}

func (DefaultFormat) RoundCount() int { return 6 }

func (DefaultFormat) RoundName(round int) string {
	if n, ok := config.RoundNames[round]; ok {
		return n
	}
	return "UNKNOWN"
}

func (DefaultFormat) SpeakingOrder(round int) []string {
	if round >= 0 && round < len(config.SpeakingOrderByRound) {
		return config.SpeakingOrderByRound[round]
	}
	return nil
}

func (DefaultFormat) MaxTokens(round int) int {
	if round == 5 {
		return 4000
	}
	return 16000
}

func (DefaultFormat) UseTools(round int) bool {
	return round >= 0 && round <= 4
}

func (DefaultFormat) DebaterKeys() []string {
	return []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
}

func (DefaultFormat) ModelID(key string) string {
	return config.Models[key]
}

func (DefaultFormat) ModelColor(key string) string {
	if c, ok := config.ModelColors[key]; ok {
		return c
	}
	return ""
}

func (DefaultFormat) ModeratorModelID() string {
	return config.ModeratorModel
}

func (DefaultFormat) SummarizerModelID() string {
	return config.SummarizerModel
}

// Compile-time checks.
var (
	_ Format = DefaultFormat{}
	_ Format = PresetFormat{}
)

// PresetFormat composes any DebateStructure (typically a Preset) with
// the config-backed ModelRegistry. This bridges the preset system's
// round-level configuration with the global model configuration.
type PresetFormat struct {
	DebateStructure // embedded: RoundCount, RoundName, SpeakingOrder, MaxTokens, UseTools
}

// NewPresetFormat creates a Format that delegates round configuration to the
// given DebateStructure and model configuration to the config package.
func NewPresetFormat(structure DebateStructure) PresetFormat {
	return PresetFormat{DebateStructure: structure}
}

func (PresetFormat) DebaterKeys() []string {
	return []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
}

func (PresetFormat) ModelID(key string) string {
	return config.Models[key]
}

func (PresetFormat) ModelColor(key string) string {
	if c, ok := config.ModelColors[key]; ok {
		return c
	}
	return ""
}

func (PresetFormat) ModeratorModelID() string {
	return config.ModeratorModel
}

func (PresetFormat) SummarizerModelID() string {
	return config.SummarizerModel
}
