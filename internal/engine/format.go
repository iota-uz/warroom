package engine

import "github.com/iota-uz/warroom/internal/config"

// Format defines the structure and rules of a debate.
// Different implementations enable different debate protocols
// (e.g. fewer rounds, different speaking orders, custom phases).
type Format interface {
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
