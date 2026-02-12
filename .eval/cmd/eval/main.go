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
		parallelism int
		cacheDir    string
		outputPath  string
		tags        string
		questionIDs string
		maxCost     float64
	)

	rootCmd := &cobra.Command{
		Use:   "eval",
		Short: "Run War Room eval benchmarks",
		Long:  "Benchmarks the debate harness against datasets with known answers (MMLU-Pro, GPQA, MATH).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runEval(cmd.Context(), evalConfig{
				Benchmark:   benchmark,
				Parallelism: parallelism,
				CacheDir:    cacheDir,
				OutputPath:  outputPath,
				Tags:        parseTags(tags),
				QuestionIDs: parseIDs(questionIDs),
				MaxCost:     maxCost,
			})
		},
	}

	rootCmd.Flags().StringVar(&benchmark, "benchmark", "mmlu_pro", "Benchmark to run: mmlu_pro, gpqa, math, or all")
	rootCmd.Flags().IntVar(&parallelism, "parallelism", 1, "Number of parallel question executions")
	rootCmd.Flags().StringVar(&cacheDir, "cache-dir", ".eval/cache", "API cache directory")
	rootCmd.Flags().StringVar(&outputPath, "output", "", "Output JSON path (default: .eval/results/<benchmark>_<timestamp>.json)")
	rootCmd.Flags().StringVar(&tags, "tags", "", "Comma-separated tags for this run")
	rootCmd.Flags().StringVar(&questionIDs, "question-ids", "", "Comma-separated question IDs to run (default: all)")
	rootCmd.Flags().Float64Var(&maxCost, "max-cost", 0, "Maximum cost in USD (0 = unlimited)")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

type evalConfig struct {
	Benchmark   string
	Parallelism int
	CacheDir    string
	OutputPath  string
	Tags        []string
	QuestionIDs []int
	MaxCost     float64
}

func runEval(ctx context.Context, cfg evalConfig) error {
	// Always use cheap models for benchmarks
	config.ApplyCheapMode()
	log.Println("Using cheap mode (nano/haiku/flash models)")

	benchmarks := []string{cfg.Benchmark}
	if cfg.Benchmark == "all" {
		benchmarks = []string{"mmlu_pro", "gpqa", "math"}
	}

	for _, bench := range benchmarks {
		if err := runBenchmark(ctx, bench, cfg); err != nil {
			return fmt.Errorf("benchmark %s: %w", bench, err)
		}
	}
	return nil
}

func runBenchmark(ctx context.Context, benchmark string, cfg evalConfig) error {
	// Resolve dataset path
	evalDir := findEvalDir()
	datasetPath := filepath.Join(evalDir, "datasets", datasetFilename(benchmark))
	if _, err := os.Stat(datasetPath); err != nil {
		return fmt.Errorf("dataset not found at %s — run curation script first", datasetPath)
	}

	// Load dataset
	questions, err := LoadDataset(datasetPath)
	if err != nil {
		return err
	}
	questions = FilterByIDs(questions, cfg.QuestionIDs)
	if len(questions) == 0 {
		return fmt.Errorf("no questions to run (check --question-ids)")
	}
	log.Printf("Running %s: %d questions, parallelism=%d", benchmark, len(questions), cfg.Parallelism)

	// Set up API with caching
	api, cacheAPI, err := setupAPI(cfg.CacheDir)
	if err != nil {
		return err
	}

	// Create runner with full debate pipeline (cheap models applied above)
	runner := &Runner{
		Provider:    openrouter.NewAPIBridge(api),
		PresetID:    preset.Strategy,
		Benchmark:   benchmark,
		Parallelism: cfg.Parallelism,
		MaxCost:     cfg.MaxCost,
	}

	// Run
	startedAt := time.Now()
	results := runner.RunAll(ctx, questions)
	finishedAt := time.Now()

	// Compute stats
	var totalCost float64
	var total int
	for i := range results {
		totalCost += results[i].Cost
		if results[i].Error == "" {
			total++
		}
	}

	// Log cache stats
	if cacheAPI != nil {
		stats := cacheAPI.Stats()
		log.Printf("Cache: %d hits, %d misses", stats.Hits, stats.Misses)
	}

	run := EvalRun{
		Benchmark:  benchmark,
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		Tags:       cfg.Tags,
		TotalCost:  totalCost,
		Accuracy:   -1, // Set by scoring script
		Questions:  results,
	}

	// Write output
	outputPath := cfg.OutputPath
	if outputPath == "" {
		resultsDir := filepath.Join(evalDir, "results")
		if err := os.MkdirAll(resultsDir, 0o755); err != nil {
			return fmt.Errorf("create results dir: %w", err)
		}
		outputPath = filepath.Join(resultsDir, fmt.Sprintf("%s_%s.json", benchmark, startedAt.Format("20060102_150405")))
	}

	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal results: %w", err)
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("write results: %w", err)
	}

	log.Printf("Results: %s", outputPath)
	log.Printf("Total cost: $%.4f | Completed: %d/%d", totalCost, total, len(questions))
	log.Printf("Run scoring: python .eval/scoring/score.py %s", outputPath)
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

func datasetFilename(benchmark string) string {
	switch benchmark {
	case "mmlu_pro":
		return "mmlu_pro_50.json"
	case "gpqa":
		return "gpqa_diamond_50.json"
	case "math":
		return "math_level5_40.json"
	default:
		return benchmark + ".json"
	}
}

func findEvalDir() string {
	// Walk up to find .eval directory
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
