package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCohensKappa_PerfectAgreement(t *testing.T) {
	r1 := []int{1, 2, 3, 4, 5, 1, 2, 3, 4, 5}
	r2 := []int{1, 2, 3, 4, 5, 1, 2, 3, 4, 5}
	k := cohensKappa(r1, r2, 5)
	assert.Equal(t, 1.0, k)
}

func TestCohensKappa_NoAgreement(t *testing.T) {
	// Systematically offset ratings — poor agreement.
	r1 := []int{1, 1, 1, 1, 1, 2, 2, 2, 2, 2}
	r2 := []int{2, 2, 2, 2, 2, 1, 1, 1, 1, 1}
	k := cohensKappa(r1, r2, 5)
	assert.Less(t, k, 0.0, "kappa should be negative for systematic disagreement")
}

func TestCohensKappa_KnownValue(t *testing.T) {
	// From standard kappa example (Wikipedia):
	// Rater1: 1,1,1,1,1,2,2,2,2,2
	// Rater2: 1,1,1,2,2,1,2,2,2,2
	// Agreement: 7/10 = 0.7, Expected: 0.5, Kappa = (0.7-0.5)/(1-0.5) = 0.4
	r1 := []int{1, 1, 1, 1, 1, 2, 2, 2, 2, 2}
	r2 := []int{1, 1, 1, 2, 2, 1, 2, 2, 2, 2}
	k := cohensKappa(r1, r2, 2)
	assert.InDelta(t, 0.4, k, 0.001)
}

func TestCohensKappa_Empty(t *testing.T) {
	assert.Equal(t, 0.0, cohensKappa(nil, nil, 5))
	assert.Equal(t, 0.0, cohensKappa([]int{}, []int{}, 5))
}

func TestComputeCost_KnownModel(t *testing.T) {
	// Just verify it returns a non-zero value for a known model key.
	cost := computeCost("opus", 1000, 500)
	assert.Greater(t, cost, 0.0)
}

func TestComputeCost_UnknownModel(t *testing.T) {
	cost := computeCost("nonexistent_model", 1000, 500)
	assert.Equal(t, 0.0, cost)
}

func TestParseIDs(t *testing.T) {
	tests := []struct {
		input string
		want  []int
	}{
		{"", nil},
		{"1", []int{1}},
		{"1,2,3", []int{1, 2, 3}},
		{" 1 , 2 , 3 ", []int{1, 2, 3}},
		{"1,abc,3", []int{1, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.want, parseIDs(tt.input))
		})
	}
}

func TestParseTags(t *testing.T) {
	assert.Nil(t, parseTags(""))
	assert.Equal(t, []string{"a", "b"}, parseTags("a,b"))
	assert.Equal(t, []string{"x"}, parseTags(" x "))
}

func TestMean(t *testing.T) {
	assert.Equal(t, 0.0, mean(nil))
	assert.Equal(t, 0.0, mean([]float64{}))
	assert.Equal(t, 3.0, mean([]float64{1, 2, 3, 4, 5}))
	assert.Equal(t, 2.5, mean([]float64{2.5}))
}

func TestClamp(t *testing.T) {
	assert.Equal(t, 1.0, clamp(0.5, 1, 5))
	assert.Equal(t, 5.0, clamp(6.0, 1, 5))
	assert.Equal(t, 3.0, clamp(3.0, 1, 5))
}

func TestRoundScore(t *testing.T) {
	assert.Equal(t, 1, roundScore(0.4))
	assert.Equal(t, 1, roundScore(1.0))
	assert.Equal(t, 3, roundScore(2.5))
	assert.Equal(t, 5, roundScore(5.0))
	assert.Equal(t, 5, roundScore(6.0))
}

func TestFilterScenariosByIDs(t *testing.T) {
	scenarios := []DecisionScenario{
		{ID: 0, Title: "A"},
		{ID: 1, Title: "B"},
		{ID: 2, Title: "C"},
	}

	// nil = all
	assert.Len(t, FilterScenariosByIDs(scenarios, nil), 3)
	// empty = all
	assert.Len(t, FilterScenariosByIDs(scenarios, []int{}), 3)
	// specific IDs
	filtered := FilterScenariosByIDs(scenarios, []int{0, 2})
	assert.Len(t, filtered, 2)
	assert.Equal(t, "A", filtered[0].Title)
	assert.Equal(t, "C", filtered[1].Title)
	// non-existent ID
	assert.Len(t, FilterScenariosByIDs(scenarios, []int{99}), 0)
}

func TestAverageJudgeScores(t *testing.T) {
	scores := []SingleJudgeScore{
		{TradeoffID: 4, RiskCoverage: 3, EvidenceQuality: 5, Actionability: 2, IntellectualHonesty: 4, Total: 3.7},
		{TradeoffID: 2, RiskCoverage: 5, EvidenceQuality: 3, Actionability: 4, IntellectualHonesty: 2, Total: 3.3},
	}
	avg := averageJudgeScores(scores)
	assert.InDelta(t, 3.0, avg.TradeoffID, 0.001)
	assert.InDelta(t, 4.0, avg.RiskCoverage, 0.001)
	assert.InDelta(t, 4.0, avg.EvidenceQuality, 0.001)
	assert.InDelta(t, 3.0, avg.Actionability, 0.001)
	assert.InDelta(t, 3.0, avg.IntellectualHonesty, 0.001)
	assert.InDelta(t, 3.5, avg.Total, 0.001)
}

func TestTrapAccuracy(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }

	scenarios := []ScenarioResult{
		{DebateTrapAvoided: boolPtr(true)},
		{DebateTrapAvoided: boolPtr(false)},
		{DebateTrapAvoided: boolPtr(true)},
		{}, // no trap data
	}

	acc := trapAccuracy(scenarios, func(s ScenarioResult) *bool { return s.DebateTrapAvoided })
	assert.InDelta(t, 2.0/3.0, acc, 0.001)
}

func TestTrapAccuracy_NoTraps(t *testing.T) {
	scenarios := []ScenarioResult{{}, {}}
	acc := trapAccuracy(scenarios, func(s ScenarioResult) *bool { return s.DebateTrapAvoided })
	assert.Equal(t, 0.0, acc)
}

func TestComputeEvalMetrics(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }

	scenarios := []ScenarioResult{
		{
			DebateJudge:       &JudgeScore{Total: 4.0},
			SingleJudge:       &JudgeScore{Total: 3.0},
			VotingJudge:       &JudgeScore{Total: 3.5},
			DebateTrapAvoided: boolPtr(true),
			SingleTrapAvoided: boolPtr(false),
			VotingTrapAvoided: boolPtr(true),
			DebateCost:        0.10,
			SingleCost:        0.02,
			VotingCost:        0.12,
		},
	}

	m := ComputeEvalMetrics(scenarios)
	assert.InDelta(t, 4.0, m.DebateScore, 0.001)
	assert.InDelta(t, 3.0, m.SingleScore, 0.001)
	assert.InDelta(t, 3.5, m.VotingScore, 0.001)
	assert.InDelta(t, 0.5, m.DebateVsVoting, 0.001)
	assert.InDelta(t, 1.0, m.DebateVsSingle, 0.001)
	assert.InDelta(t, 1.0, m.DebateTrapAccuracy, 0.001)
	assert.InDelta(t, 0.0, m.SingleTrapAccuracy, 0.001)
	assert.InDelta(t, 1.0, m.VotingTrapAccuracy, 0.001)
	// Cost efficiency = debate score / debate cost = 4.0 / 0.10 = 40.0
	assert.InDelta(t, 40.0, m.CostEfficiency, 0.001)
}

func TestFormatAnalyses_SortedKeys(t *testing.T) {
	analyses := map[string]string{
		"zeta": "Z analysis",
		"alpha": "A analysis",
	}
	result := formatAnalyses(analyses)
	// alpha should come before zeta
	alphaIdx := len("Independent analyst responses:\n\n")
	require.Contains(t, result, "=== Analyst 1 ===\nA analysis")
	require.Contains(t, result, "=== Analyst 2 ===\nZ analysis")
	_ = alphaIdx
}

func TestLoadDecisionDataset_Validation(t *testing.T) {
	// Test that the actual dataset passes validation.
	scenarios, err := LoadDecisionDataset("../../.eval/datasets/decisions.json")
	require.NoError(t, err)
	assert.Len(t, scenarios, 20)

	// Check category distribution.
	cats := map[string]int{}
	for _, s := range scenarios {
		cats[s.Category]++
	}
	assert.Equal(t, 5, cats["trap"])
	assert.Equal(t, 5, cats["technology"])
	assert.Equal(t, 5, cats["resource_allocation"])
	assert.Equal(t, 5, cats["strategy"])

	// All trap scenarios should have trap metadata.
	for _, s := range scenarios {
		if s.Category == "trap" {
			assert.NotNil(t, s.Trap, "scenario %d (%s) missing trap metadata", s.ID, s.Title)
		}
	}
}
