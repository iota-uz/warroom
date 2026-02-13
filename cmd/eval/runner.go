package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	promptpkg "github.com/iota-uz/warroom/internal/prompt"
)

// Runner executes eval questions with controlled parallelism.
type Runner struct {
	Provider    debate.Provider
	PresetID    preset.PresetID
	Parallelism int
	MaxCost     float64

	mu          sync.Mutex
	totalCost   float64
	costAborted atomic.Bool
}

// RunAll executes all questions and returns results.
func (r *Runner) RunAll(ctx context.Context, questions []DatasetQuestion) []QuestionResult {
	results := make([]QuestionResult, len(questions))
	sem := make(chan struct{}, r.Parallelism)

	var wg sync.WaitGroup
	for i, q := range questions {
		wg.Add(1)
		go func(idx int, question DatasetQuestion) {
			defer wg.Done()
			sem <- struct{}{} // acquire
			defer func() { <-sem }()

			if r.costAborted.Load() {
				results[idx] = QuestionResult{
					ID:          question.ID,
					Question:    question.Question,
					GroundTruth: question.GroundTruth,
					Error:       "aborted: max cost exceeded",
				}
				return
			}

			results[idx] = r.runOne(ctx, question)

			// Check cost limit
			if r.MaxCost > 0 {
				r.mu.Lock()
				r.totalCost += results[idx].Cost
				over := r.totalCost > r.MaxCost
				r.mu.Unlock()
				if over {
					r.costAborted.Store(true)
					log.Printf("Max cost $%.2f exceeded (total $%.4f). Aborting remaining questions.", r.MaxCost, r.totalCost)
				}
			}
		}(i, q)
	}
	wg.Wait()
	return results
}

// runOne executes a single question through the debate pipeline.
func (r *Runner) runOne(ctx context.Context, q DatasetQuestion) QuestionResult {
	start := time.Now()

	topic := formatTopic(q)

	p := preset.Get(r.PresetID)
	if p == nil {
		p = preset.Get(preset.Strategy)
	}

	// Build tool schemas from existing tool definitions.
	toolSchemas := openrouter.ToolSchemasFromOpenAI(openrouter.DebateTools)

	// Build pipeline using the prompt package's factory.
	pipeline := promptpkg.BuildPipeline(promptpkg.PipelineOpts{
		Preset:      p,
		NoDiscovery: true,
		ToolSchemas: toolSchemas,
	})

	agents := promptpkg.BuildAgentSet(p)
	state := debate.NewState()
	state.Topic = topic

	cfg := debate.RunConfig{
		Provider: r.Provider,
		Agents:   agents,
		Session:  debate.NullSession{},
		State:    state,
	}

	result, err := debate.Run(ctx, pipeline, cfg, func(phase debate.Phase, status string) {
		log.Printf("  [Q%d] %s", q.ID, status)
	})
	duration := time.Since(start).Seconds()

	qType := "open_ended"
	if q.IsMultipleChoice() {
		qType = "multiple_choice"
	}

	qr := QuestionResult{
		ID:               q.ID,
		Question:         q.Question,
		GroundTruth:      q.GroundTruth,
		Source:           q.Source,
		Type:             qType,
		DurationSecs:     duration,
		Cost:             result.TotalCost,
		PromptTokens:     result.PromptTokens,
		CompletionTokens: result.CompletionTokens,
		Verdict:          result.Verdict,
		RoundResults:     result.RoundResults,
	}

	if err != nil {
		qr.Error = err.Error()
		return qr
	}

	qr.PredictedAnswer = ExtractAnswer(q, result.RoundResults)
	return qr
}

// formatTopic converts a dataset question into a debate topic string.
// Routing is by question type (multiple-choice vs open-ended), not benchmark name.
func formatTopic(q DatasetQuestion) string {
	if q.IsMultipleChoice() {
		topic := q.Question + "\n\nChoices:\n"
		letters := make([]string, 0, len(q.Choices))
		for letter := range q.Choices {
			letters = append(letters, letter)
		}
		sort.Strings(letters)
		for _, letter := range letters {
			topic += fmt.Sprintf("(%s) %s\n", letter, q.Choices[letter])
		}
		last := letters[len(letters)-1]
		topic += fmt.Sprintf("\nProvide your final answer as a single letter (A, B, ..., or %s).", last)
		topic += "\nFINAL_ANSWER: <letter>"
		return topic
	}
	return q.Question + "\n\nProvide your final answer.\nFINAL_ANSWER: <answer>"
}
