package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	promptpkg "github.com/iota-uz/warroom/internal/prompt"
)

// configPricingAdapter implements debate.PricingProvider using config.ModelPricing.
type configPricingAdapter struct{}

func (configPricingAdapter) PriceForModel(modelID string) (float64, float64) {
	if p, ok := config.ModelPricing[modelID]; ok {
		return p[0], p[1]
	}
	return 2.0, 10.0
}

// Runner executes eval scenarios through the debate pipeline.
type Runner struct {
	Provider    debate.Provider
	PresetID    preset.PresetID
	Parallelism int
	MaxCost     float64
}

// DebateResult holds the output from a debate run for one scenario.
type DebateResult struct {
	ID               int
	Output           string // all rounds concatenated
	Cost             float64
	PromptTokens     int
	CompletionTokens int
	DurationSecs     float64
	RoundResults     map[int]map[string]string
	Error            string
}

// RunAllScenarios executes all decision scenarios through the debate pipeline.
func (r *Runner) RunAllScenarios(ctx context.Context, scenarios []DecisionScenario) []DebateResult {
	results := make([]DebateResult, len(scenarios))
	pr := parallelRunner{parallelism: r.Parallelism, maxCost: r.MaxCost}

	pr.run(ctx, len(scenarios), func(ctx context.Context, i int) {
		results[i] = r.runScenario(ctx, scenarios[i])
		pr.addCost(results[i].Cost)
	})

	return results
}

// runScenario executes a single scenario through the debate pipeline.
func (r *Runner) runScenario(ctx context.Context, s DecisionScenario) DebateResult {
	topic := s.ToTopic()

	p := preset.Get(r.PresetID)
	if p == nil {
		p = preset.Get(preset.Strategy)
	}

	toolSchemas := openrouter.ToolSchemasFromOpenAI(openrouter.DebateTools)

	pipeline := promptpkg.BuildPipeline(promptpkg.PipelineOpts{
		Preset:      p,
		NoDiscovery: true,
		ToolSchemas: toolSchemas,
	})

	agents := promptpkg.BuildAgentSet(p)
	state := debate.NewState()
	state.Cost.Pricing = configPricingAdapter{}
	state.Cost.ModelIDLookup = func(k string) string { return config.Models[k] }
	state.Topic = topic

	cfg := debate.RunConfig{
		Provider: r.Provider,
		Agents:   agents,
		Session:  debate.NullSession{},
		State:    state,
	}

	result, err := debate.Run(ctx, pipeline, cfg, func(_ debate.Phase, status string) {
		log.Printf("  [S%d] %s", s.ID, status)
	})

	dr := DebateResult{
		ID:               s.ID,
		Cost:             result.TotalCost,
		PromptTokens:     result.PromptTokens,
		CompletionTokens: result.CompletionTokens,
		RoundResults:     result.RoundResults,
	}

	if err != nil {
		dr.Error = err.Error()
		return dr
	}

	dr.Output = buildDebateOutput(result)
	return dr
}

// buildDebateOutput concatenates all round results and verdict into a single output text.
func buildDebateOutput(result debate.RunResult) string {
	var sb strings.Builder

	roundNames := map[int]string{
		0: "RESEARCH", 1: "PITCH", 2: "CHALLENGE",
		3: "CONVERGENCE", 4: "SYNTHESIS", 5: "FINAL VOTE",
	}

	rounds := make([]int, 0, len(result.RoundResults))
	for r := range result.RoundResults {
		rounds = append(rounds, r)
	}
	sort.Ints(rounds)

	for _, r := range rounds {
		models := result.RoundResults[r]
		if len(models) == 0 {
			continue
		}

		name := roundNames[r]
		if name == "" {
			name = fmt.Sprintf("ROUND %d", r)
		}
		sb.WriteString(fmt.Sprintf("=== Round %d: %s ===\n\n", r, name))

		keys := make([]string, 0, len(models))
		for k := range models {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			sb.WriteString("--- " + k + " ---\n")
			sb.WriteString(models[k])
			sb.WriteString("\n\n")
		}
	}

	if result.Verdict != "" {
		sb.WriteString("=== VERDICT ===\n\n")
		sb.WriteString(result.Verdict)
		sb.WriteString("\n")
	}

	return sb.String()
}
