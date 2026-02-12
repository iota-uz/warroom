package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iota-uz/warroom/internal/engine"
	"github.com/iota-uz/warroom/internal/openrouter"
)

// Runner executes eval questions with controlled parallelism.
type Runner struct {
	API         openrouter.OpenRouterAPI
	Format      engine.Format
	Benchmark   string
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

// runOne executes a single question through the debate engine.
func (r *Runner) runOne(ctx context.Context, q DatasetQuestion) QuestionResult {
	start := time.Now()

	// Format the question as a debate topic
	topic := formatTopic(q, r.Benchmark)

	sess := &nullSession{}
	eng := engine.New(engine.Options{
		API:          r.API,
		Format:       r.Format,
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: topic,
	})

	result, err := eng.Run(ctx)
	duration := time.Since(start).Seconds()

	qr := QuestionResult{
		ID:               q.ID,
		Question:         q.Question,
		GroundTruth:      q.GroundTruth,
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

	qr.PredictedAnswer = ExtractAnswer(result.Verdict, r.Benchmark)
	return qr
}

// formatTopic converts a dataset question into a debate topic string.
func formatTopic(q DatasetQuestion, benchmark string) string {
	switch benchmark {
	case "gpqa":
		topic := q.Question + "\n\nChoices:\n"
		letters := make([]string, 0, len(q.Choices))
		for letter := range q.Choices {
			letters = append(letters, letter)
		}
		sort.Strings(letters)
		for _, letter := range letters {
			topic += fmt.Sprintf("(%s) %s\n", letter, q.Choices[letter])
		}
		topic += "\nProvide your final answer as a single letter (A, B, C, or D)."
		topic += "\nFINAL_ANSWER: <letter>"
		return topic
	case "gsm8k":
		return q.Question + "\n\nProvide your final numeric answer.\nFINAL_ANSWER: <number>"
	case "math":
		return q.Question + "\n\nProvide your final answer.\nFINAL_ANSWER: <answer>"
	default:
		return q.Question + "\n\nFINAL_ANSWER: <answer>"
	}
}

// nullSession is a no-op SessionWriter for eval runs.
type nullSession struct{}

func (nullSession) EnsureDir() (string, error)   { return "/dev/null", nil }
func (nullSession) Dir() string                  { return "/dev/null" }
func (nullSession) WriteTopic(string) error       { return nil }
func (nullSession) WriteRound(int, string, string, map[string]string, [][]string) error {
	return nil
}
func (nullSession) WriteRoundModel(int, string, string, string) error { return nil }
func (nullSession) WriteRoundSummary(int, string) error               { return nil }
func (nullSession) WriteAnonymization(map[string]string, map[string]string, string) error {
	return nil
}
func (nullSession) WriteVerdict(string, string, map[string]string, map[string]string, float64, []string, string, string, string) error {
	return nil
}
func (nullSession) WriteCostReport(string) error    { return nil }
func (nullSession) WriteKnowledgeBase([]byte) error { return nil }
