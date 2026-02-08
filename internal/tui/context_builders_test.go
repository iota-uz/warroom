package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildResearchDossier(t *testing.T) {
	r0 := map[string]string{"gpt": "research text", "opus": "other"}
	assignments := map[string]string{"gpt": "IMPLEMENTATION", "opus": "RISKS"}
	got := BuildResearchDossier(r0, assignments, 5000)
	assert.Contains(t, got, "GPT")
	assert.Contains(t, got, "IMPLEMENTATION")
	assert.Contains(t, got, "research text")
	assert.Contains(t, got, "OPUS")
	assert.Contains(t, got, "RISKS")
	gotNil := BuildResearchDossier(nil, nil, 100)
	assert.Equal(t, "(no research available)", gotNil)
}

func TestBuildPriorRoundContent(t *testing.T) {
	order := []string{"a", "b", "c"}
	results := map[string]string{"a": "textA", "c": "textC", "b": "textB"}
	getCodename := func(s string) string {
		if s == "a" {
			return "Alpha"
		}
		if s == "b" {
			return "Beta"
		}
		if s == "c" {
			return "Gamma"
		}
		return s
	}
	got := BuildPriorRoundContent(0, order, results, getCodename)
	assert.Contains(t, got, "Proposal Alpha")
	assert.Contains(t, got, "textA")
	assert.Contains(t, got, "Proposal Beta")
	assert.Contains(t, got, "textB")
	assert.Contains(t, got, "Proposal Gamma")
	assert.Contains(t, got, "textC")
	assert.Less(t, strings.Index(got, "Alpha"), strings.Index(got, "Beta"))
	assert.Less(t, strings.Index(got, "Beta"), strings.Index(got, "Gamma"))
}

func TestBuildR1PriorPitches(t *testing.T) {
	order := []string{"a", "b", "c"}
	results := map[string]string{"a": "pitchA", "b": "pitchB", "c": "pitchC"}
	getCodename := func(s string) string { return strings.ToUpper(s) }
	got := BuildR1PriorPitches(order, results, getCodename, 2)
	assert.Contains(t, got, "pitchA")
	assert.Contains(t, got, "pitchB")
	assert.NotContains(t, got, "pitchC")
}

func TestBuildR5PriorVotes(t *testing.T) {
	order := []string{"a", "b"}
	results := map[string]string{"a": "voteA", "b": "voteB"}
	getCodename := func(s string) string { return s + "_code" }
	got := BuildR5PriorVotes(order, results, getCodename, 1)
	assert.Contains(t, got, "voteA")
	assert.NotContains(t, got, "voteB")
}

func TestBuildR4PriorDebate(t *testing.T) {
	roundResults := map[int]map[string]string{
		1: {"gpt": "pitch1"},
		2: {"gpt": "challenge2"},
		3: {"gpt": "conv3"},
	}
	orderByRound := [][]string{
		nil, {"gpt"}, {"gpt"}, {"gpt"},
	}
	getCodename := func(s string) string { return "X" }
	got := BuildR4PriorDebate(roundResults, orderByRound, getCodename)
	assert.Contains(t, got, "Round 1 — Pitches")
	assert.Contains(t, got, "pitch1")
	assert.Contains(t, got, "Round 2 — Challenges")
	assert.Contains(t, got, "challenge2")
	assert.Contains(t, got, "Round 3 — Convergence")
	assert.Contains(t, got, "conv3")
}

// Adversarial tests: edge cases that might break the implementation.
func TestContextBuilders_Adversarial(t *testing.T) {
	t.Run("BuildResearchDossier empty assignment map", func(t *testing.T) {
		r0 := map[string]string{"gpt": "x"}
		got := BuildResearchDossier(r0, nil, 100)
		assert.Contains(t, got, "RESEARCH")
	})
	t.Run("BuildResearchDossier maxChars zero", func(t *testing.T) {
		r0 := map[string]string{"gpt": "long text"}
		got := BuildResearchDossier(r0, nil, 0)
		assert.Contains(t, got, "truncated")
	})
	t.Run("BuildPriorRoundContent getCodename returns empty", func(t *testing.T) {
		order := []string{"a"}
		results := map[string]string{"a": "text"}
		getCodename := func(string) string { return "" }
		got := BuildPriorRoundContent(0, order, results, getCodename)
		assert.Contains(t, got, "text")
	})
	t.Run("BuildR1PriorPitches currentModelIx negative", func(t *testing.T) {
		order := []string{"a"}
		results := map[string]string{"a": "x"}
		got := BuildR1PriorPitches(order, results, func(s string) string { return s }, -1)
		assert.Empty(t, got)
	})
	t.Run("BuildR1PriorPitches currentModelIx larger than order", func(t *testing.T) {
		order := []string{"a"}
		results := map[string]string{"a": "x"}
		got := BuildR1PriorPitches(order, results, func(s string) string { return s }, 10)
		assert.Contains(t, got, "x")
	})
	t.Run("BuildR4PriorDebate roundResults nil", func(t *testing.T) {
		orderByRound := [][]string{nil, {"gpt"}, {"gpt"}, {"gpt"}}
		got := BuildR4PriorDebate(nil, orderByRound, func(s string) string { return s })
		assert.Empty(t, got)
	})
	t.Run("BuildR4PriorDebate orderByRound empty", func(t *testing.T) {
		got := BuildR4PriorDebate(map[int]map[string]string{1: {"gpt": "x"}}, [][]string{}, func(s string) string { return s })
		assert.Empty(t, got)
	})
}
