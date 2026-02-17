package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/spf13/cobra"
)

func main() {
	var (
		benchmark   string
		mode        string
		parallelism int
		cacheDir    string
		outputPath  string
		tags        string
		scenarioIDs string
		maxCost     float64
		noJudge     bool
	)

	rootCmd := &cobra.Command{
		Use:   "eval",
		Short: "Run War Room eval benchmarks",
		Long:  "Benchmarks the debate system against decision scenarios with LLM-as-judge scoring.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runEval(cmd.Context(), evalConfig{
				Benchmark:   benchmark,
				Mode:        mode,
				Parallelism: parallelism,
				CacheDir:    cacheDir,
				OutputPath:  outputPath,
				Tags:        parseTags(tags),
				ScenarioIDs: parseIDs(scenarioIDs),
				MaxCost:     maxCost,
				NoJudge:     noJudge,
			})
		},
	}

	rootCmd.Flags().StringVar(&benchmark, "benchmark", "decisions", "Benchmark dataset to run")
	rootCmd.Flags().StringVar(&mode, "mode", "debate", "Run mode: debate, single, voting, or all")
	rootCmd.Flags().IntVar(&parallelism, "parallelism", 1, "Number of parallel scenario executions")
	rootCmd.Flags().StringVar(&cacheDir, "cache-dir", ".eval/cache", "API cache directory")
	rootCmd.Flags().StringVar(&outputPath, "output", "", "Output JSON path (default: .eval/results/<benchmark>_<timestamp>.json)")
	rootCmd.Flags().StringVar(&tags, "tags", "", "Comma-separated tags for this run")
	rootCmd.Flags().StringVar(&scenarioIDs, "scenario-ids", "", "Comma-separated scenario IDs to run (default: all)")
	rootCmd.Flags().Float64Var(&maxCost, "max-cost", 0, "Maximum cost in USD (0 = unlimited)")
	rootCmd.Flags().BoolVar(&noJudge, "no-judge", false, "Skip LLM-as-judge scoring (just generate outputs)")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

type evalConfig struct {
	Benchmark   string
	Mode        string // "debate", "single", "voting", "all"
	Parallelism int
	CacheDir    string
	OutputPath  string
	Tags        []string
	ScenarioIDs []int
	MaxCost     float64
	NoJudge     bool
}

func runEval(ctx context.Context, cfg evalConfig) error {
	// Validate mode.
	switch cfg.Mode {
	case "debate", "single", "voting", "all":
	default:
		return fmt.Errorf("invalid mode %q: must be debate, single, voting, or all", cfg.Mode)
	}

	// Always use cheap models for benchmarks.
	config.ApplyCheapMode()
	log.Println("Using cheap mode (nano/haiku/flash models)")

	return runDecisionBenchmark(ctx, cfg)
}

func runDecisionBenchmark(ctx context.Context, cfg evalConfig) error {
	evalDir := findEvalDir()
	datasetPath := filepath.Join(evalDir, "datasets", cfg.Benchmark+".json")
	if _, err := os.Stat(datasetPath); err != nil {
		return fmt.Errorf("dataset not found at %s", datasetPath)
	}

	scenarios, err := LoadDecisionDataset(datasetPath)
	if err != nil {
		return err
	}
	scenarios = FilterScenariosByIDs(scenarios, cfg.ScenarioIDs)
	if len(scenarios) == 0 {
		return fmt.Errorf("no scenarios to run (check --scenario-ids)")
	}
	log.Printf("Running %s: %d scenarios, mode=%s, parallelism=%d",
		cfg.Benchmark, len(scenarios), cfg.Mode, cfg.Parallelism)

	// Set up API with caching.
	api, cacheAPI, err := setupAPI(cfg.CacheDir)
	if err != nil {
		return err
	}

	startedAt := time.Now()
	results := make([]ScenarioResult, len(scenarios))
	for i, s := range scenarios {
		results[i] = ScenarioResult{
			ID:       s.ID,
			Title:    s.Title,
			Category: s.Category,
			Scenario: s.Scenario,
		}
	}

	runDebate := cfg.Mode == "debate" || cfg.Mode == "all"
	runSingle := cfg.Mode == "single" || cfg.Mode == "all"
	runVoting := cfg.Mode == "voting" || cfg.Mode == "all"

	// Run debate mode.
	if runDebate {
		log.Println("--- Running debate mode ---")
		debateRunner := &Runner{
			Provider:    openrouter.NewAPIBridge(api),
			PresetID:    preset.Strategy,
			Parallelism: cfg.Parallelism,
			MaxCost:     cfg.MaxCost,
		}
		debateResults := debateRunner.RunAllScenarios(ctx, scenarios)
		for i, dr := range debateResults {
			results[i].DebateOutput = dr.Output
			results[i].DebateCost = dr.Cost
			results[i].DebateDurationSecs = dr.DurationSecs
			results[i].RoundResults = dr.RoundResults
			if dr.Error != "" {
				results[i].Error = appendError(results[i].Error, "debate: "+dr.Error)
			}
		}
	}

	// Run single-model baseline.
	if runSingle {
		log.Println("--- Running single-model baseline ---")
		singleRunner := &SingleModelRunner{
			API:         api,
			Parallelism: cfg.Parallelism,
			MaxCost:     cfg.MaxCost,
		}
		singleResults := singleRunner.RunAll(ctx, scenarios)
		for i, sr := range singleResults {
			results[i].SingleOutput = sr.Output
			results[i].SingleCost = sr.Cost
			results[i].SingleDurationSecs = sr.DurationSecs
			if sr.Error != "" {
				results[i].Error = appendError(results[i].Error, "single: "+sr.Error)
			}
		}
	}

	// Run voting baseline.
	if runVoting {
		log.Println("--- Running voting baseline ---")
		votingRunner := &VotingRunner{
			API:         api,
			Parallelism: cfg.Parallelism,
			MaxCost:     cfg.MaxCost,
		}
		votingResults := votingRunner.RunAll(ctx, scenarios)
		for i, vr := range votingResults {
			results[i].VotingOutput = vr.Output
			results[i].VotingCost = vr.Cost
			results[i].VotingDurationSecs = vr.DurationSecs
			if vr.Error != "" {
				results[i].Error = appendError(results[i].Error, "voting: "+vr.Error)
			}
		}
	}

	// Run LLM-as-judge scoring (parallel across scenarios).
	if !cfg.NoJudge {
		log.Println("--- Running LLM-as-judge ---")
		judge := NewJudge(api, []string{"gpt", "gemini"})

		pr := parallelRunner{parallelism: cfg.Parallelism}
		pr.run(ctx, len(scenarios), func(_ context.Context, i int) {
			judge.JudgeScenario(scenarios[i], &results[i])
			log.Printf("  [S%d] %s — debate=%.1f single=%.1f voting=%.1f",
				scenarios[i].ID, scenarios[i].Title,
				scoreOrZero(results[i].DebateJudge),
				scoreOrZero(results[i].SingleJudge),
				scoreOrZero(results[i].VotingJudge))
		})
	}

	finishedAt := time.Now()

	// Compute aggregate metrics and cost.
	var totalCost float64
	for _, r := range results {
		totalCost += r.DebateCost + r.SingleCost + r.VotingCost
	}

	run := EvalRun{
		Benchmark:  cfg.Benchmark,
		Mode:       cfg.Mode,
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		Tags:       cfg.Tags,
		TotalCost:  totalCost,
		Scenarios:  results,
	}

	if !cfg.NoJudge {
		run.Metrics = ComputeEvalMetrics(results)
		log.Print("\n" + FormatMetricsSummary(run.Metrics))
	}

	// Log cache stats.
	if cacheAPI != nil {
		stats := cacheAPI.Stats()
		log.Printf("Cache: %d hits, %d misses", stats.Hits, stats.Misses)
	}

	// Write output.
	outputPath := cfg.OutputPath
	if outputPath == "" {
		resultsDir := filepath.Join(evalDir, "results")
		if err := os.MkdirAll(resultsDir, 0o755); err != nil {
			return fmt.Errorf("create results dir: %w", err)
		}
		outputPath = filepath.Join(resultsDir, fmt.Sprintf("%s_%s.json",
			cfg.Benchmark, startedAt.Format("20060102_150405")))
	}

	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal results: %w", err)
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("write results: %w", err)
	}

	log.Printf("Results: %s", outputPath)
	log.Printf("Total cost: $%.4f | Mode: %s | Scenarios: %d", totalCost, cfg.Mode, len(scenarios))
	if !cfg.NoJudge {
		log.Printf("Score: python .eval/scoring/score.py %s", outputPath)
	}
	return nil
}

func setupAPI(cacheDir string) (openrouter.OpenRouterAPI, *openrouter.CachingAPI, error) {
	live := openrouter.NewLiveAPI()
	if cacheDir == "" {
		return live, nil, nil
	}
	cached, err := openrouter.NewCachingAPI(live, cacheDir)
	if err != nil {
		return nil, nil, fmt.Errorf("setup cache: %w", err)
	}
	return cached, cached, nil
}

func findEvalDir() string {
	dir, _ := os.Getwd()
	for {
		evalDir := filepath.Join(dir, ".eval")
		if info, err := os.Stat(evalDir); err == nil && info.IsDir() {
			return evalDir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ".eval"
}

func parseTags(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			tags = append(tags, p)
		}
	}
	return tags
}

func parseIDs(s string) []int {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	ids := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if id, err := strconv.Atoi(p); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func scoreOrZero(s *JudgeScore) float64 {
	if s == nil {
		return 0
	}
	return s.Total
}

func appendError(existing, newErr string) string {
	if existing == "" {
		return newErr
	}
	return existing + "; " + newErr
}
