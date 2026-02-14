package main

import (
	"context"
	"time"

	"github.com/iota-uz/warroom/internal/openrouter"
)

const singleModelKey = "opus" // best available model for single-model baseline

const singleSystemPrompt = `You are a senior decision analyst. Analyze the following decision scenario from multiple angles.

Structure your analysis:
1. Frame the core decision and key tradeoffs
2. Analyze each option's strengths and weaknesses
3. Identify risks, failure modes, and second-order effects
4. Consider what's not obvious — hidden assumptions, base rate neglect, misleading metrics
5. Provide a concrete, actionable recommendation with reasoning

Be intellectually honest about uncertainties. Back claims with evidence or reasoning, not hand-waving.`

// SingleModelRunner runs scenarios through a single model (no debate).
type SingleModelRunner struct {
	API         openrouter.OpenRouterAPI
	Parallelism int
	MaxCost     float64
}

// RunAll executes all scenarios through the single-model baseline.
func (r *SingleModelRunner) RunAll(ctx context.Context, scenarios []DecisionScenario) []BaselineResult {
	results := make([]BaselineResult, len(scenarios))
	pr := parallelRunner{parallelism: r.Parallelism, maxCost: r.MaxCost}

	pr.run(ctx, len(scenarios), func(_ context.Context, i int) {
		results[i] = r.runOne(scenarios[i])
		pr.addCost(results[i].Cost)
	})

	return results
}

func (r *SingleModelRunner) runOne(s DecisionScenario) BaselineResult {
	start := time.Now()
	topic := s.ToTopic()

	messages := []openrouter.Message{
		{Role: "system", Content: singleSystemPrompt},
		{Role: "user", Content: topic},
	}

	content, promptTok, completionTok, err := r.API.Call(singleModelKey, messages, 4096)
	duration := time.Since(start).Seconds()
	cost := computeCost(singleModelKey, promptTok, completionTok)

	result := BaselineResult{
		ID:               s.ID,
		Cost:             cost,
		PromptTokens:     promptTok,
		CompletionTokens: completionTok,
		DurationSecs:     duration,
	}
	if err != nil {
		result.Error = err.Error()
	} else {
		result.Output = content
	}
	return result
}

// BaselineResult holds the output from a baseline run for one scenario.
type BaselineResult struct {
	ID               int
	Output           string
	Cost             float64
	PromptTokens     int
	CompletionTokens int
	DurationSecs     float64
	Error            string
}
