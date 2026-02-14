package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
)

const votingSystemPrompt = `You are a senior decision analyst. Analyze the following decision scenario thoroughly.

Structure your analysis:
1. Frame the core decision and key tradeoffs
2. Analyze each option's strengths and weaknesses
3. Identify risks, failure modes, and second-order effects
4. Consider what's not obvious — hidden assumptions, base rate neglect, misleading metrics
5. Provide a concrete, actionable recommendation with reasoning

Be intellectually honest about uncertainties. Back claims with evidence or reasoning, not hand-waving.`

const synthesisPrompt = `You are a synthesis analyst. Below are independent analyses of the same decision scenario from multiple expert analysts. Your job is to synthesize them into a single, comprehensive analysis.

Do NOT simply concatenate or summarize. Instead:
1. Identify areas of agreement and disagreement across analysts
2. Resolve conflicts by evaluating the strength of each argument
3. Surface any insights that only one or two analysts caught
4. Provide a unified recommendation that accounts for the full range of perspectives
5. Note genuine uncertainties where analysts disagree for good reasons`

// votingModelKeys are the 6 debate models that independently analyze each scenario.
// Derived from config.SpeakingOrderByRound[0] (the 6 debate participants).
var votingModelKeys = config.SpeakingOrderByRound[0]

const synthesisModelKey = "summarizer" // 7th model synthesizes the results

// VotingRunner runs scenarios through majority-synthesis baseline:
// 6 models answer independently, a 7th synthesizes.
type VotingRunner struct {
	API         openrouter.OpenRouterAPI
	Parallelism int
	MaxCost     float64
}

// RunAll executes all scenarios through the voting baseline.
func (r *VotingRunner) RunAll(ctx context.Context, scenarios []DecisionScenario) []BaselineResult {
	results := make([]BaselineResult, len(scenarios))
	pr := parallelRunner{parallelism: r.Parallelism, maxCost: r.MaxCost}

	pr.run(ctx, len(scenarios), func(_ context.Context, i int) {
		results[i] = r.runOne(scenarios[i])
		pr.addCost(results[i].Cost)
	})

	return results
}

func (r *VotingRunner) runOne(s DecisionScenario) BaselineResult {
	start := time.Now()
	topic := s.ToTopic()

	messages := []openrouter.Message{
		{Role: "system", Content: votingSystemPrompt},
		{Role: "user", Content: topic},
	}

	// Phase 1: Get independent analyses from all models in parallel.
	type modelResult struct {
		key     string
		content string
		pTok    int
		cTok    int
		err     error
	}
	resultsCh := make(chan modelResult, len(votingModelKeys))

	var wg sync.WaitGroup
	for _, mk := range votingModelKeys {
		wg.Add(1)
		go func(modelKey string) {
			defer wg.Done()
			content, pTok, cTok, err := r.API.Call(modelKey, messages, 4096)
			resultsCh <- modelResult{modelKey, content, pTok, cTok, err}
		}(mk)
	}
	wg.Wait()
	close(resultsCh)

	// Collect results.
	var totalCost float64
	var totalPTok, totalCTok int
	analyses := make(map[string]string)
	var errors []string

	for mr := range resultsCh {
		totalPTok += mr.pTok
		totalCTok += mr.cTok
		totalCost += computeCost(mr.key, mr.pTok, mr.cTok)
		if mr.err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", mr.key, mr.err))
			continue
		}
		analyses[mr.key] = mr.content
	}

	if len(analyses) == 0 {
		return BaselineResult{
			ID:    s.ID,
			Error: fmt.Sprintf("all models failed: %s", strings.Join(errors, "; ")),
			Cost:  totalCost,
		}
	}

	// Phase 2: Synthesize with 7th model.
	analysisText := formatAnalyses(analyses)
	synthMessages := []openrouter.Message{
		{Role: "system", Content: synthesisPrompt},
		{Role: "user", Content: "Original scenario:\n" + topic + "\n\n" + analysisText},
	}

	synthContent, sPTok, sCTok, synthErr := r.API.Call(synthesisModelKey, synthMessages, 4096)
	totalPTok += sPTok
	totalCTok += sCTok
	totalCost += computeCost(synthesisModelKey, sPTok, sCTok)

	duration := time.Since(start).Seconds()

	result := BaselineResult{
		ID:               s.ID,
		Cost:             totalCost,
		PromptTokens:     totalPTok,
		CompletionTokens: totalCTok,
		DurationSecs:     duration,
	}
	if synthErr != nil {
		result.Error = synthErr.Error()
	} else {
		result.Output = synthContent
	}
	if len(errors) > 0 {
		partialErr := "partial failures: " + strings.Join(errors, "; ")
		if result.Error != "" {
			result.Error += "; "
		}
		result.Error += partialErr
	}
	return result
}

// formatAnalyses formats the independent model analyses for synthesis.
func formatAnalyses(analyses map[string]string) string {
	keys := make([]string, 0, len(analyses))
	for k := range analyses {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString("Independent analyst responses:\n\n")
	for i, k := range keys {
		sb.WriteString(fmt.Sprintf("=== Analyst %d ===\n", i+1))
		sb.WriteString(analyses[k])
		sb.WriteString("\n\n")
	}
	return sb.String()
}

// computeCost estimates USD cost from token counts using model registry pricing.
func computeCost(modelKey string, promptTokens, completionTokens int) float64 {
	modelID := config.ModelIDForKey(modelKey)
	if modelID == "" {
		log.Printf("computeCost: unknown model key %q", modelKey)
		return 0
	}
	pricing, err := config.PricingByID(modelID)
	if err != nil {
		log.Printf("computeCost: no pricing for model %q (%s)", modelKey, modelID)
		return 0
	}
	inputCostPerM := pricing.InputPerM
	outputCostPerM := pricing.OutputPerM
	return (float64(promptTokens)*inputCostPerM + float64(completionTokens)*outputCostPerM) / 1_000_000
}
