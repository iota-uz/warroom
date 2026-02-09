package tui

import (
	"github.com/iota-uz/warroom/internal/engine"
	"github.com/iota-uz/warroom/internal/prompts"
)

// Context builder functions delegate to the engine package.
// These thin wrappers are kept so existing tests can import them from tui
// without importing the engine package directly.

// BuildResearchDossier formats round 0 results as a research dossier string.
func BuildResearchDossier(r0 map[string]string, researchAssignments map[string]string, maxChars int) string {
	return engine.BuildResearchDossier(r0, researchAssignments, maxChars)
}

// BuildPriorRoundContent formats one round's results in stable speaker order.
func BuildPriorRoundContent(round int, order []string, results map[string]string, getCodename func(string) string) string {
	return engine.BuildPriorRoundContent(round, order, results, getCodename)
}

// BuildR1PriorPitches returns formatted prior pitches for round 1.
func BuildR1PriorPitches(order []string, results map[string]string, getCodename func(string) string, currentModelIx int) string {
	return engine.BuildR1PriorPitches(order, results, getCodename, currentModelIx)
}

// BuildR5PriorVotes returns formatted prior votes for round 5.
func BuildR5PriorVotes(order []string, results map[string]string, getCodename func(string) string, currentModelIx int) string {
	return engine.BuildR5PriorVotes(order, results, getCodename, currentModelIx)
}

// BuildR4PriorDebate returns formatted R1+R2+R3 content for the synthesis round.
func BuildR4PriorDebate(roundResults map[int]map[string]string, orderByRound [][]string, getCodename func(string) string) string {
	format := &sliceFormat{orders: orderByRound}
	return engine.BuildR4PriorDebate(roundResults, format, getCodename)
}

// sliceFormat adapts a [][]string to the engine.Format interface for BuildR4PriorDebate.
type sliceFormat struct {
	orders [][]string
}

func (f *sliceFormat) RoundCount() int { return len(f.orders) }
func (f *sliceFormat) RoundName(round int) string {
	return ""
}
func (f *sliceFormat) SpeakingOrder(round int) []string {
	if round >= 0 && round < len(f.orders) {
		return f.orders[round]
	}
	return nil
}
func (f *sliceFormat) MaxTokens(round int) int     { return 16000 }
func (f *sliceFormat) UseTools(round int) bool      { return false }
func (f *sliceFormat) DebaterKeys() []string        { return nil }
func (f *sliceFormat) ModelID(key string) string    { return "" }
func (f *sliceFormat) ModelColor(key string) string { return "" }
func (f *sliceFormat) ModeratorModelID() string     { return "" }
func (f *sliceFormat) SummarizerModelID() string    { return "" }

// DefaultResearchAssignments returns prompts.ResearchAssignments.
func DefaultResearchAssignments() map[string]string {
	return prompts.ResearchAssignments
}

// DefaultSpeakingOrderByRound returns the speaking order for all rounds.
func DefaultSpeakingOrderByRound() [][]string {
	f := engine.DefaultFormat{}
	var orders [][]string
	for r := 0; r < f.RoundCount(); r++ {
		orders = append(orders, f.SpeakingOrder(r))
	}
	return orders
}
