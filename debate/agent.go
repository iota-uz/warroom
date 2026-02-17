package debate

// Agent represents a single LLM participant in the debate.
type Agent struct {
	Key     string // unique identifier (e.g. "gpt", "opus")
	ModelID string // LLM model identifier for the provider
	Color   string // display color code (hex or ANSI)
}

// AgentSet defines the complete agent configuration for a debate.
// It replaces the old Format/DebateStructure/ModelRegistry interfaces
// with a single concrete type.
type AgentSet struct {
	// Debaters is the ordered list of debate agents.
	Debaters []Agent

	// ModeratorModelID is the model ID used for moderation and auto-mod.
	ModeratorModelID string
	// SummarizerModelID is the model ID used for round summaries.
	SummarizerModelID string

	// RoundNames maps round index to display name (e.g. 0→"RESEARCH").
	RoundNames map[int]string
	// SpeakingOrder maps round index to ordered agent keys.
	SpeakingOrder [][]string
	// MaxTokensByRound overrides the default max tokens for specific rounds.
	// Rounds not in this map use DefaultMaxTokens.
	MaxTokensByRound map[int]int
	// DefaultMaxTokens is the default max tokens for model calls (default: 16000).
	DefaultMaxTokens int
	// ToolRounds specifies which rounds have tools enabled.
	// If nil, all rounds except the last have tools.
	ToolRounds map[int]bool

	// Verdict labels for the final output.
	VerdictTitle          string
	VerdictSynthesisLabel string
	VerdictVoteLabel      string

	// HasNativeSearch returns whether the given model ID has built-in web search.
	// Unknown model IDs should return (false, nil) or a descriptive error.
	// When nil, no model is considered to have native search.
	HasNativeSearch func(modelID string) (bool, error)
}

// DebaterKeys returns the keys of all debater agents.
func (as *AgentSet) DebaterKeys() []string {
	keys := make([]string, len(as.Debaters))
	for i, a := range as.Debaters {
		keys[i] = a.Key
	}
	return keys
}

// ModelID returns the LLM model identifier for a given agent key.
func (as *AgentSet) ModelID(key string) string {
	for _, a := range as.Debaters {
		if a.Key == key {
			return a.ModelID
		}
	}
	return ""
}

// ModelColor returns the display color for a given agent key.
func (as *AgentSet) ModelColor(key string) string {
	for _, a := range as.Debaters {
		if a.Key == key {
			return a.Color
		}
	}
	return ""
}

// RoundCount returns the total number of rounds.
func (as *AgentSet) RoundCount() int {
	return len(as.SpeakingOrder)
}

// RoundName returns the display name for a round.
func (as *AgentSet) RoundName(round int) string {
	if n, ok := as.RoundNames[round]; ok {
		return n
	}
	return "UNKNOWN"
}

// SpeakingOrderForRound returns the ordered agent keys for a round.
func (as *AgentSet) SpeakingOrderForRound(round int) []string {
	if round >= 0 && round < len(as.SpeakingOrder) {
		return as.SpeakingOrder[round]
	}
	return nil
}

// MaxTokens returns the max tokens for a model call in the given round.
func (as *AgentSet) MaxTokens(round int) int {
	if mt, ok := as.MaxTokensByRound[round]; ok {
		return mt
	}
	if as.DefaultMaxTokens > 0 {
		return as.DefaultMaxTokens
	}
	return 16000
}

// UseTools returns whether tools should be enabled for the given round.
func (as *AgentSet) UseTools(round int) bool {
	if as.ToolRounds != nil {
		return as.ToolRounds[round]
	}
	// Default: tools for all rounds except the last.
	return round >= 0 && round < as.RoundCount()-1
}

// IsNativeSearch returns true if the given model ID has built-in search.
// Errors from the lookup function (e.g. unknown model) are treated as false.
func (as *AgentSet) IsNativeSearch(modelID string) bool {
	if as.HasNativeSearch == nil {
		return false
	}
	has, err := as.HasNativeSearch(modelID)
	return err == nil && has
}

// SpeakingOrderMatrix returns the full speaking order for all rounds.
func (as *AgentSet) SpeakingOrderMatrix() [][]string {
	out := make([][]string, len(as.SpeakingOrder))
	copy(out, as.SpeakingOrder)
	return out
}
