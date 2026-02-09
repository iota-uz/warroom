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
func BuildPriorRoundContent(round int, order []string, results map[string]string, codenames map[string]string) string {
	return engine.BuildPriorRoundContent(round, order, results, codenames)
}

// BuildR1PriorPitches returns formatted prior pitches for round 1.
func BuildR1PriorPitches(order []string, results map[string]string, codenames map[string]string, currentModelIx int) string {
	return engine.BuildR1PriorPitches(order, results, codenames, currentModelIx)
}

// BuildR5PriorVotes returns formatted prior votes for round 5.
func BuildR5PriorVotes(order []string, results map[string]string, codenames map[string]string, currentModelIx int) string {
	return engine.BuildR5PriorVotes(order, results, codenames, currentModelIx)
}

// BuildR4PriorDebate returns formatted R1+R2+R3 content for the synthesis round.
func BuildR4PriorDebate(roundResults map[int]map[string]string, orderByRound [][]string, codenames map[string]string) string {
	structure := &sliceStructure{orders: orderByRound}
	return engine.BuildR4PriorDebate(roundResults, structure, codenames)
}

// sliceStructure adapts a [][]string to engine.DebateStructure for BuildR4PriorDebate.
type sliceStructure struct {
	orders [][]string
}

func (f *sliceStructure) RoundCount() int { return len(f.orders) }
func (f *sliceStructure) RoundName(round int) string {
	return ""
}
func (f *sliceStructure) SpeakingOrder(round int) []string {
	if round >= 0 && round < len(f.orders) {
		return f.orders[round]
	}
	return nil
}
func (f *sliceStructure) MaxTokens(round int) int { return 16000 }
func (f *sliceStructure) UseTools(round int) bool  { return false }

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
