package main

import "time"

// EvalRun is the top-level output written to the results JSON file.
type EvalRun struct {
	Benchmark  string    `json:"benchmark"`
	Mode       string    `json:"mode"` // "debate", "single", "voting", "all"
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Tags       []string  `json:"tags,omitempty"`
	TotalCost  float64   `json:"total_cost_usd"`

	// Judge-based metrics (set after judging).
	Metrics *EvalMetrics `json:"metrics,omitempty"`

	// Per-scenario results.
	Scenarios []ScenarioResult `json:"scenarios"`
}

// EvalMetrics contains aggregate metrics across all scenarios.
type EvalMetrics struct {
	// Mean judge scores by mode.
	DebateScore float64 `json:"debate_score,omitempty"`
	SingleScore float64 `json:"single_score,omitempty"`
	VotingScore float64 `json:"voting_score,omitempty"`

	// Headline metrics.
	DebateVsVoting float64 `json:"debate_vs_voting"` // debate - voting score
	DebateVsSingle float64 `json:"debate_vs_single"` // debate - single score

	// Per-mode trap accuracy (fraction of traps correctly identified).
	DebateTrapAccuracy float64 `json:"debate_trap_accuracy"`
	SingleTrapAccuracy float64 `json:"single_trap_accuracy"`
	VotingTrapAccuracy float64 `json:"voting_trap_accuracy"`

	// Cost efficiency: debate score per debate dollar.
	CostEfficiency float64 `json:"cost_efficiency"`

	// Inter-judge agreement.
	InterJudgeKappa float64 `json:"inter_judge_kappa"`
}

// ScenarioResult is the per-scenario outcome.
type ScenarioResult struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Scenario string `json:"scenario"`

	// Outputs from each mode (populated based on --mode).
	DebateOutput string `json:"debate_output,omitempty"`
	SingleOutput string `json:"single_output,omitempty"`
	VotingOutput string `json:"voting_output,omitempty"`

	// Judge scores per mode (set after judging).
	DebateJudge *JudgeScore `json:"debate_judge,omitempty"`
	SingleJudge *JudgeScore `json:"single_judge,omitempty"`
	VotingJudge *JudgeScore `json:"voting_judge,omitempty"`

	// Trap-specific: did each mode identify why the obvious choice is wrong?
	DebateTrapAvoided *bool `json:"debate_trap_avoided,omitempty"`
	SingleTrapAvoided *bool `json:"single_trap_avoided,omitempty"`
	VotingTrapAvoided *bool `json:"voting_trap_avoided,omitempty"`

	// Cost and performance per mode.
	DebateCost         float64 `json:"debate_cost_usd,omitempty"`
	SingleCost         float64 `json:"single_cost_usd,omitempty"`
	VotingCost         float64 `json:"voting_cost_usd,omitempty"`
	DebateDurationSecs float64 `json:"debate_duration_secs,omitempty"`
	SingleDurationSecs float64 `json:"single_duration_secs,omitempty"`
	VotingDurationSecs float64 `json:"voting_duration_secs,omitempty"`

	// Raw round results from debate mode (for debugging).
	RoundResults map[int]map[string]string `json:"round_results,omitempty"`

	Error string `json:"error,omitempty"`
}

// JudgeScore contains the rubric-based LLM judge evaluation.
type JudgeScore struct {
	// Dimension scores (1-5 scale).
	TradeoffID          float64 `json:"tradeoff_identification"`
	RiskCoverage        float64 `json:"risk_coverage"`
	EvidenceQuality     float64 `json:"evidence_quality"`
	Actionability       float64 `json:"actionability"`
	IntellectualHonesty float64 `json:"intellectual_honesty"`

	// Weighted total score.
	Total float64 `json:"total"`

	// Per-judge raw scores (for inter-judge agreement).
	JudgeScores []SingleJudgeScore `json:"judge_scores,omitempty"`
}

// SingleJudgeScore is one judge model's raw scores.
type SingleJudgeScore struct {
	JudgeModel          string  `json:"judge_model"`
	TradeoffID          float64 `json:"tradeoff_identification"`
	RiskCoverage        float64 `json:"risk_coverage"`
	EvidenceQuality     float64 `json:"evidence_quality"`
	Actionability       float64 `json:"actionability"`
	IntellectualHonesty float64 `json:"intellectual_honesty"`
	Total               float64 `json:"total"`
}

// Dimension weights for computing the weighted total.
const (
	WeightTradeoff = 0.25
	WeightRisk     = 0.25
	WeightEvidence = 0.20
	WeightAction   = 0.15
	WeightHonesty  = 0.15
)
