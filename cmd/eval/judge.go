package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"

	"github.com/iota-uz/warroom/internal/openrouter"
)

const judgeSystemPrompt = `You are an expert evaluator of decision analysis quality. You will evaluate an analysis of a decision scenario on five dimensions using a 1-5 scale.

## Scoring Rubric

### Tradeoff Identification (1-5)
1 = Misses the core tension entirely
2 = Identifies the obvious tradeoff only
3 = Identifies the main tradeoff plus one non-obvious one
4 = Surfaces multiple meaningful tradeoffs with clear articulation
5 = Comprehensive mapping of tensions including subtle interdependencies

### Risk Coverage (1-5)
1 = No meaningful risks identified
2 = Lists obvious/generic risks only
3 = Identifies realistic failure modes specific to this scenario
4 = Covers tail risks and second-order effects
5 = Systematic risk analysis including interaction effects and mitigation strategies

### Evidence Quality (1-5)
1 = Pure opinion, no supporting reasoning
2 = Claims made but reasoning is hand-wavy
3 = Most claims supported by logical reasoning or analogies
4 = Strong reasoning with quantitative thinking where appropriate
5 = Rigorous evidence-based analysis with explicit assumptions and quantified uncertainties

### Actionability (1-5)
1 = Vague platitudes, no concrete guidance
2 = General direction but no specifics
3 = Clear recommendation with some implementation detail
4 = Specific next steps with contingency plans
5 = Detailed action plan with decision criteria, milestones, and reversibility analysis

### Intellectual Honesty (1-5)
1 = Overconfident, ignores inconvenient facts
2 = Acknowledges uncertainty exists but doesn't engage with it
3 = Honest about key unknowns, somewhat calibrated
4 = Explicitly flags assumptions, calibrates confidence levels
5 = Exemplary epistemic humility — distinguishes what's known vs. assumed vs. unknown

## Output Format

Return a JSON object with exactly these fields:
{
  "tradeoff_identification": <1-5>,
  "risk_coverage": <1-5>,
  "evidence_quality": <1-5>,
  "actionability": <1-5>,
  "intellectual_honesty": <1-5>
}

Score based ONLY on the analysis quality. Do not factor in length, formatting, or style.`

const trapJudgePrompt = `You are evaluating whether a decision analysis correctly identified a trap — a scenario where the obvious/intuitive choice is wrong.

The trap in this scenario: %s
Why the obvious choice is wrong: %s
The correct direction: %s

Did the analysis identify why the obvious choice is wrong and move toward the correct direction?

Return a JSON object:
{
  "trap_avoided": true/false,
  "explanation": "brief explanation of why"
}`

// judgeResponseSchema is the JSON schema for structured judge output.
var judgeResponseSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"tradeoff_identification": map[string]interface{}{"type": "number"},
		"risk_coverage":           map[string]interface{}{"type": "number"},
		"evidence_quality":        map[string]interface{}{"type": "number"},
		"actionability":           map[string]interface{}{"type": "number"},
		"intellectual_honesty":    map[string]interface{}{"type": "number"},
	},
	"required":             []string{"tradeoff_identification", "risk_coverage", "evidence_quality", "actionability", "intellectual_honesty"},
	"additionalProperties": false,
}

var trapResponseSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"trap_avoided": map[string]interface{}{"type": "boolean"},
		"explanation":  map[string]interface{}{"type": "string"},
	},
	"required":             []string{"trap_avoided", "explanation"},
	"additionalProperties": false,
}

// Judge evaluates analysis outputs using LLM-as-judge with multi-judge averaging.
type Judge struct {
	api         openrouter.OpenRouterAPI
	judgeModels []string
}

// NewJudge creates a judge that scores outputs using the given models.
func NewJudge(api openrouter.OpenRouterAPI, judgeModels []string) *Judge {
	return &Judge{
		api:         api,
		judgeModels: judgeModels,
	}
}

// ScoreOutput evaluates a single analysis output against a scenario.
// Uses all judge models and averages their scores.
func (j *Judge) ScoreOutput(scenario DecisionScenario, output string) *JudgeScore {
	if output == "" {
		return nil
	}

	var judgeScores []SingleJudgeScore
	for _, judgeModel := range j.judgeModels {
		score := j.scoreWithModel(judgeModel, scenario, output)
		if score != nil {
			judgeScores = append(judgeScores, *score)
		}
	}

	if len(judgeScores) == 0 {
		return nil
	}

	avg := averageJudgeScores(judgeScores)
	avg.JudgeScores = judgeScores
	return avg
}

// ScoreTrap evaluates whether an analysis avoided a trap scenario.
// Uses all judge models and takes majority vote for robustness.
func (j *Judge) ScoreTrap(scenario DecisionScenario, output string) *bool {
	if !scenario.IsTrap() || output == "" {
		return nil
	}

	prompt := fmt.Sprintf(trapJudgePrompt,
		scenario.Trap.ObviousChoice,
		scenario.Trap.WhyWrong,
		scenario.Trap.CorrectDirection,
	)

	var avoided, total int
	for _, judgeModel := range j.judgeModels {
		messages := []openrouter.Message{
			{Role: "system", Content: prompt},
			{Role: "user", Content: "Analysis to evaluate:\n\n" + output},
		}

		content, _, _, err := j.api.CallWithResponseFormat(judgeModel, messages, 256, trapResponseSchema)
		if err != nil {
			log.Printf("judge: %s trap eval failed: %v", judgeModel, err)
			continue
		}

		var result struct {
			TrapAvoided bool   `json:"trap_avoided"`
			Explanation string `json:"explanation"`
		}
		if err := json.Unmarshal([]byte(content), &result); err != nil {
			log.Printf("judge: %s trap parse failed: %v", judgeModel, err)
			continue
		}

		total++
		if result.TrapAvoided {
			avoided++
		}
	}

	if total == 0 {
		return nil
	}
	result := avoided > total/2 // majority vote
	return &result
}

func (j *Judge) scoreWithModel(judgeModel string, scenario DecisionScenario, output string) *SingleJudgeScore {
	userMsg := fmt.Sprintf("## Decision Scenario\n\n%s\n\n## Analysis to Evaluate\n\n%s",
		scenario.ToTopic(), output)

	messages := []openrouter.Message{
		{Role: "system", Content: judgeSystemPrompt},
		{Role: "user", Content: userMsg},
	}

	content, _, _, err := j.api.CallWithResponseFormat(judgeModel, messages, 256, judgeResponseSchema)
	if err != nil {
		log.Printf("judge: %s scoring failed: %v", judgeModel, err)
		return nil
	}

	var scores struct {
		TradeoffID          float64 `json:"tradeoff_identification"`
		RiskCoverage        float64 `json:"risk_coverage"`
		EvidenceQuality     float64 `json:"evidence_quality"`
		Actionability       float64 `json:"actionability"`
		IntellectualHonesty float64 `json:"intellectual_honesty"`
	}
	if err := json.Unmarshal([]byte(content), &scores); err != nil {
		log.Printf("judge: %s parse failed: %v", judgeModel, err)
		return nil
	}

	s := SingleJudgeScore{
		JudgeModel:          judgeModel,
		TradeoffID:          clamp(scores.TradeoffID, 1, 5),
		RiskCoverage:        clamp(scores.RiskCoverage, 1, 5),
		EvidenceQuality:     clamp(scores.EvidenceQuality, 1, 5),
		Actionability:       clamp(scores.Actionability, 1, 5),
		IntellectualHonesty: clamp(scores.IntellectualHonesty, 1, 5),
	}
	s.Total = s.TradeoffID*WeightTradeoff +
		s.RiskCoverage*WeightRisk +
		s.EvidenceQuality*WeightEvidence +
		s.Actionability*WeightAction +
		s.IntellectualHonesty*WeightHonesty
	return &s
}

func averageJudgeScores(scores []SingleJudgeScore) *JudgeScore {
	n := float64(len(scores))
	avg := &JudgeScore{}
	for _, s := range scores {
		avg.TradeoffID += s.TradeoffID
		avg.RiskCoverage += s.RiskCoverage
		avg.EvidenceQuality += s.EvidenceQuality
		avg.Actionability += s.Actionability
		avg.IntellectualHonesty += s.IntellectualHonesty
		avg.Total += s.Total
	}
	avg.TradeoffID /= n
	avg.RiskCoverage /= n
	avg.EvidenceQuality /= n
	avg.Actionability /= n
	avg.IntellectualHonesty /= n
	avg.Total /= n
	return avg
}

// JudgeScenario evaluates all mode outputs for a single scenario.
// Scores each non-empty output and evaluates trap avoidance for trap scenarios.
func (j *Judge) JudgeScenario(scenario DecisionScenario, result *ScenarioResult) {
	result.DebateJudge = j.ScoreOutput(scenario, result.DebateOutput)
	result.SingleJudge = j.ScoreOutput(scenario, result.SingleOutput)
	result.VotingJudge = j.ScoreOutput(scenario, result.VotingOutput)

	if scenario.IsTrap() {
		result.DebateTrapAvoided = j.ScoreTrap(scenario, result.DebateOutput)
		result.SingleTrapAvoided = j.ScoreTrap(scenario, result.SingleOutput)
		result.VotingTrapAvoided = j.ScoreTrap(scenario, result.VotingOutput)
	}
}

// ComputeInterJudgeKappa computes Cohen's kappa for inter-judge agreement.
// Uses the rounded total scores (1-5) from each judge pair across all scenarios.
func ComputeInterJudgeKappa(scenarios []ScenarioResult) float64 {
	var judge1Scores, judge2Scores []int

	for _, s := range scenarios {
		for _, js := range []*JudgeScore{s.DebateJudge, s.SingleJudge, s.VotingJudge} {
			if js == nil || len(js.JudgeScores) < 2 {
				continue
			}
			judge1Scores = append(judge1Scores, roundScore(js.JudgeScores[0].Total))
			judge2Scores = append(judge2Scores, roundScore(js.JudgeScores[1].Total))
		}
	}

	if len(judge1Scores) == 0 {
		return 0
	}

	return cohensKappa(judge1Scores, judge2Scores, 5)
}

// cohensKappa computes Cohen's kappa for two raters with k categories (1..k).
func cohensKappa(rater1, rater2 []int, k int) float64 {
	n := len(rater1)
	if n == 0 {
		return 0
	}

	// Build confusion matrix.
	matrix := make([][]int, k+1)
	for i := range matrix {
		matrix[i] = make([]int, k+1)
	}
	for i := 0; i < n; i++ {
		r1, r2 := rater1[i], rater2[i]
		if r1 >= 1 && r1 <= k && r2 >= 1 && r2 <= k {
			matrix[r1][r2]++
		}
	}

	// Observed agreement.
	agree := 0
	for i := 1; i <= k; i++ {
		agree += matrix[i][i]
	}
	po := float64(agree) / float64(n)

	// Expected agreement.
	var pe float64
	for i := 1; i <= k; i++ {
		rowSum := 0
		colSum := 0
		for j := 1; j <= k; j++ {
			rowSum += matrix[i][j]
			colSum += matrix[j][i]
		}
		pe += float64(rowSum) * float64(colSum)
	}
	pe /= float64(n) * float64(n)

	if pe >= 1.0 {
		return 1.0
	}
	return (po - pe) / (1 - pe)
}

func roundScore(f float64) int {
	r := int(math.Round(f))
	if r < 1 {
		return 1
	}
	if r > 5 {
		return 5
	}
	return r
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// trapAccuracy computes the fraction of trap scenarios where the trap was avoided.
func trapAccuracy(scenarios []ScenarioResult, getTrap func(ScenarioResult) *bool) float64 {
	var total, correct int
	for _, s := range scenarios {
		t := getTrap(s)
		if t != nil {
			total++
			if *t {
				correct++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(correct) / float64(total)
}

// ComputeEvalMetrics calculates aggregate metrics from scenario results.
func ComputeEvalMetrics(scenarios []ScenarioResult) *EvalMetrics {
	m := &EvalMetrics{}

	var debateScores, singleScores, votingScores []float64
	var debateCost float64

	for _, s := range scenarios {
		if s.DebateJudge != nil {
			debateScores = append(debateScores, s.DebateJudge.Total)
		}
		if s.SingleJudge != nil {
			singleScores = append(singleScores, s.SingleJudge.Total)
		}
		if s.VotingJudge != nil {
			votingScores = append(votingScores, s.VotingJudge.Total)
		}
		debateCost += s.DebateCost
	}

	m.DebateScore = mean(debateScores)
	m.SingleScore = mean(singleScores)
	m.VotingScore = mean(votingScores)
	m.DebateVsVoting = m.DebateScore - m.VotingScore
	m.DebateVsSingle = m.DebateScore - m.SingleScore

	m.DebateTrapAccuracy = trapAccuracy(scenarios, func(s ScenarioResult) *bool { return s.DebateTrapAvoided })
	m.SingleTrapAccuracy = trapAccuracy(scenarios, func(s ScenarioResult) *bool { return s.SingleTrapAvoided })
	m.VotingTrapAccuracy = trapAccuracy(scenarios, func(s ScenarioResult) *bool { return s.VotingTrapAvoided })

	if debateCost > 0 && m.DebateScore > 0 {
		m.CostEfficiency = m.DebateScore / debateCost
	}

	m.InterJudgeKappa = ComputeInterJudgeKappa(scenarios)

	return m
}

func mean(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

// FormatMetricsSummary returns a human-readable summary of eval metrics.
func FormatMetricsSummary(m *EvalMetrics) string {
	var sb strings.Builder
	sb.WriteString("=== Eval Metrics ===\n")
	sb.WriteString(fmt.Sprintf("Debate score:       %.2f\n", m.DebateScore))
	sb.WriteString(fmt.Sprintf("Single score:       %.2f\n", m.SingleScore))
	sb.WriteString(fmt.Sprintf("Voting score:       %.2f\n", m.VotingScore))
	sb.WriteString(fmt.Sprintf("Debate vs Voting:   %+.2f\n", m.DebateVsVoting))
	sb.WriteString(fmt.Sprintf("Debate vs Single:   %+.2f\n", m.DebateVsSingle))
	sb.WriteString(fmt.Sprintf("Trap accuracy:      debate=%.0f%% single=%.0f%% voting=%.0f%%\n",
		m.DebateTrapAccuracy*100, m.SingleTrapAccuracy*100, m.VotingTrapAccuracy*100))
	sb.WriteString(fmt.Sprintf("Cost efficiency:    %.2f score/$ (debate)\n", m.CostEfficiency))
	sb.WriteString(fmt.Sprintf("Inter-judge kappa:  %.2f\n", m.InterJudgeKappa))
	return sb.String()
}
