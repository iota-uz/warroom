package tui

import (
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/prompts"
)

// BuildResearchDossier formats round 0 results as a research dossier string.
// researchAssignments maps model name to assignment label (e.g. from prompts.ResearchAssignments).
func BuildResearchDossier(r0 map[string]string, researchAssignments map[string]string, maxChars int) string {
	if r0 == nil {
		return "(no research available)"
	}
	var parts []string
	for name, text := range r0 {
		a := researchAssignments[name]
		if a == "" {
			a = "RESEARCH"
		}
		truncated := text
		if len(truncated) > maxChars {
			truncated = truncated[:maxChars] + "\n... [truncated]"
		}
		parts = append(parts, fmt.Sprintf("**%s — %s:**\n%s", strings.ToUpper(name), a, truncated))
	}
	return strings.Join(parts, "\n\n---\n\n")
}

// BuildPriorRoundContent formats one round's results in stable speaker order (Proposal Codename: ...).
// Each entry is truncated to MaxTargetedContextChars to prevent context explosion
// (e.g. Opus receiving 417K tokens when it sees 5 prior models' full R2 outputs).
func BuildPriorRoundContent(round int, order []string, results map[string]string, getCodename func(string) string) string {
	if order == nil || results == nil || getCodename == nil {
		return ""
	}
	var parts []string
	for _, key := range order {
		text, ok := results[key]
		if !ok {
			continue
		}
		// Truncate each model's output to prevent context explosion
		if len(text) > prompts.MaxTargetedContextChars {
			text = text[:prompts.MaxTargetedContextChars] + "\n... [truncated]"
		}
		code := getCodename(key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR1PriorPitches returns formatted prior pitches for round 1 (only indices < currentModelIx).
func BuildR1PriorPitches(order []string, results map[string]string, getCodename func(string) string, currentModelIx int) string {
	if order == nil || results == nil || getCodename == nil {
		return ""
	}
	var parts []string
	for i := 0; i < currentModelIx && i < len(order); i++ {
		key := order[i]
		text, ok := results[key]
		if !ok {
			continue
		}
		// Truncate each prior pitch
		if len(text) > prompts.MaxTargetedContextChars {
			text = text[:prompts.MaxTargetedContextChars] + "\n... [truncated]"
		}
		code := getCodename(key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR5PriorVotes returns formatted prior votes for round 5 (only indices < currentModelIx).
func BuildR5PriorVotes(order []string, results map[string]string, getCodename func(string) string, currentModelIx int) string {
	if order == nil || results == nil || getCodename == nil {
		return ""
	}
	var parts []string
	for i := 0; i < currentModelIx && i < len(order); i++ {
		key := order[i]
		text, ok := results[key]
		if !ok {
			continue
		}
		code := getCodename(key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR4PriorDebate returns formatted R1 + R2 + R3 content for the synthesis round.
func BuildR4PriorDebate(roundResults map[int]map[string]string, orderByRound [][]string, getCodename func(string) string) string {
	if orderByRound == nil || getCodename == nil {
		return ""
	}
	var sections []string
	for _, round := range []int{1, 2, 3} {
		if round >= len(orderByRound) {
			continue
		}
		results, ok := roundResults[round]
		if !ok {
			continue
		}
		s := BuildPriorRoundContent(round, orderByRound[round], results, getCodename)
		if s == "" {
			continue
		}
		titles := []string{"Round 1 — Pitches:", "Round 2 — Challenges:", "Round 3 — Convergence:"}
		title := titles[0]
		if round >= 1 && round <= 3 {
			title = titles[round-1]
		}
		sections = append(sections, title+"\n\n"+s)
	}
	return strings.Join(sections, "\n\n---\n\n")
}

// DefaultResearchAssignments returns the default research assignments map (prompts.ResearchAssignments).
// Exposed so tests can pass it without importing prompts.
func DefaultResearchAssignments() map[string]string {
	return prompts.ResearchAssignments
}

// DefaultSpeakingOrderByRound returns config.SpeakingOrderByRound.
// Exposed so tests can pass it without importing config.
func DefaultSpeakingOrderByRound() [][]string {
	return config.SpeakingOrderByRound
}
