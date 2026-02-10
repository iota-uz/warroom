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

// Format composes DebateStructure and ModelRegistry and provides verdict copy for WriteVerdict.
// The Engine requires a full Format; components that only need round info
// can accept DebateStructure, and those that only need model config
// can accept ModelRegistry.
type Format interface {
	DebateStructure
	ModelRegistry
	// VerdictLabels returns the title and section labels for the verdict document.
	VerdictTitle() string
	VerdictSynthesisLabel() string
	VerdictVoteLabel() string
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

func (DefaultFormat) VerdictTitle() string          { return "WAR ROOM v6 — FINAL VERDICT" }
func (DefaultFormat) VerdictSynthesisLabel() string { return "Synthesized Strategy" }
func (DefaultFormat) VerdictVoteLabel() string      { return "Final Votes — Confidence Weighted" }

// Compile-time checks.
var (
	_ Format = DefaultFormat{}
	_ Format = PresetFormat{}
)

// PresetFormat composes any DebateStructure (typically a Preset) with
// the config-backed ModelRegistry and optional verdict labels.
type PresetFormat struct {
	DebateStructure
	VerdictTitleStr          string
	VerdictSynthesisLabelStr string
	VerdictVoteLabelStr      string
}

// NewPresetFormat creates a Format that delegates round configuration to the
// given DebateStructure and model configuration to the config package.
// Verdict labels default to strategy-style; use NewPresetFormatWithLabels for preset-specific copy.
func NewPresetFormat(structure DebateStructure) PresetFormat {
	return PresetFormat{
		DebateStructure:          structure,
		VerdictTitleStr:          "WAR ROOM v6 — FINAL VERDICT",
		VerdictSynthesisLabelStr: "Synthesized Strategy",
		VerdictVoteLabelStr:      "Final Votes — Confidence Weighted",
	}
}

// NewPresetFormatWithLabels returns a PresetFormat with the given verdict labels (e.g. from a preset).
func NewPresetFormatWithLabels(structure DebateStructure, verdictTitle, synthLabel, voteLabel string) PresetFormat {
	pf := NewPresetFormat(structure)
	if verdictTitle != "" {
		pf.VerdictTitleStr = verdictTitle
	}
	if synthLabel != "" {
		pf.VerdictSynthesisLabelStr = synthLabel
	}
	if voteLabel != "" {
		pf.VerdictVoteLabelStr = voteLabel
	}
	return pf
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

func (p PresetFormat) VerdictTitle() string          { return p.VerdictTitleStr }
func (p PresetFormat) VerdictSynthesisLabel() string { return p.VerdictSynthesisLabelStr }
func (p PresetFormat) VerdictVoteLabel() string      { return p.VerdictVoteLabelStr }
