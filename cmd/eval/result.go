package main

import "time"

// EvalRun is the top-level output written to the results JSON file.
type EvalRun struct {
	Benchmark   string         `json:"benchmark"`
	StartedAt   time.Time      `json:"started_at"`
	FinishedAt  time.Time      `json:"finished_at"`
	Tags        []string       `json:"tags,omitempty"`
	TotalCost   float64        `json:"total_cost_usd"`
	Accuracy    float64        `json:"accuracy"`
	Questions   []QuestionResult `json:"questions"`
}

// QuestionResult is the per-question outcome.
type QuestionResult struct {
	ID               int                       `json:"id"`
	Question         string                    `json:"question"`
	GroundTruth      string                    `json:"ground_truth"`
	PredictedAnswer  string                    `json:"predicted_answer"`
	Correct          *bool                     `json:"correct"`          // nil until scored
	Verdict          string                    `json:"verdict"`
	Source           string                    `json:"source,omitempty"`
	Type             string                    `json:"type,omitempty"`   // "multiple_choice" or "open_ended"
	Cost             float64                   `json:"cost_usd"`
	PromptTokens     int                       `json:"prompt_tokens"`
	CompletionTokens int                       `json:"completion_tokens"`
	DurationSecs     float64                   `json:"duration_secs"`
	Error            string                    `json:"error,omitempty"`
	RoundResults     map[int]map[string]string `json:"round_results,omitempty"`
}
