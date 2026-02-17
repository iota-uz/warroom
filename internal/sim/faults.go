package sim

import (
	"fmt"
	"math/rand"
	"os"
	"sync"

	"github.com/iota-uz/warroom/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
)

const (
	FaultModeSafety   = "safety"
	FaultModeLiveness = "liveness"
)

// FaultConfig controls the probability and types of faults injected during simulation.
type FaultConfig struct {
	// Mode selects the fault policy. Default is safety.
	Mode string

	// CoreModels is used in liveness mode: calls for these model keys never fault,
	// while non-core models may be made permanently unavailable.
	CoreModels map[string]bool

	// APIErrorRate is the probability (0.0-1.0) of an LLM call returning an error.
	APIErrorRate float64

	// APIEmptyRate is the probability (0.0-1.0) of an LLM call returning empty content.
	APIEmptyRate float64

	// MalformedToolRate is the probability of a discovery tool call having bad JSON args.
	MalformedToolRate float64

	// FSWriteErrorRate is the probability of a file write returning an error.
	FSWriteErrorRate float64

	// FSReadErrorRate is the probability of a file read returning an error.
	FSReadErrorRate float64
}

// NoFaults returns a FaultConfig with all rates set to zero.
func NoFaults() FaultConfig { return FaultConfig{} }

// SwarmFaults derives fault rates from a seed for swarm testing.
// Different seeds explore different fault distributions.
func SwarmFaults(rng *rand.Rand) FaultConfig {
	return FaultConfig{
		Mode:              FaultModeSafety,
		APIErrorRate:      rng.Float64() * 0.15,
		APIEmptyRate:      rng.Float64() * 0.05,
		MalformedToolRate: rng.Float64() * 0.03,
		FSWriteErrorRate:  rng.Float64() * 0.05,
		FSReadErrorRate:   rng.Float64() * 0.02,
	}
}

// LivenessFaults constructs a liveness-mode configuration:
// - selects a stable "core" set of models
// - makes non-core debate model calls permanently fail
// - heals (disables) FS faults to focus on progress when a quorum is available
func LivenessFaults(seed int64, base FaultConfig) FaultConfig {
	rng := rand.New(rand.NewSource(seed))
	cfg := base
	cfg.Mode = FaultModeLiveness

	// Ensure deterministic core selection.
	if cfg.CoreModels == nil {
		cfg.CoreModels = make(map[string]bool)
	}

	// Always-core service models.
	for _, k := range []string{"opus", "moderator", "summarizer", "sonar"} {
		cfg.CoreModels[k] = true
	}

	// Choose a "quorum" of debate models: 4 of 6.
	debate := []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
	rng.Shuffle(len(debate), func(i, j int) { debate[i], debate[j] = debate[j], debate[i] })
	for i := 0; i < len(debate) && i < 4; i++ {
		cfg.CoreModels[debate[i]] = true
	}

	// Heal core: prevent FS faults in liveness mode.
	cfg.FSWriteErrorRate = 0
	cfg.FSReadErrorRate = 0

	return cfg
}

// --- FaultyAPI wraps an OpenRouterAPI with fault injection ---

// FaultyAPI decorates an OpenRouterAPI with random fault injection.
type FaultyAPI struct {
	Inner openrouter.OpenRouterAPI
	Cfg   FaultConfig
	Rng   *rand.Rand
	mu    sync.Mutex // protects Rng (not goroutine-safe)
}

func (f *FaultyAPI) randFloat64() float64 {
	f.mu.Lock()
	v := f.Rng.Float64()
	f.mu.Unlock()
	return v
}

func (f *FaultyAPI) randIntn(n int) int {
	f.mu.Lock()
	v := f.Rng.Intn(n)
	f.mu.Unlock()
	return v
}

func (f *FaultyAPI) isCore(modelKey string) bool {
	if f.Cfg.Mode != FaultModeLiveness {
		return false
	}
	if f.Cfg.CoreModels == nil {
		return false
	}
	return f.Cfg.CoreModels[modelKey]
}

func (f *FaultyAPI) shouldPermanentlyFail(modelKey string) bool {
	if f.Cfg.Mode != FaultModeLiveness {
		return false
	}
	// Non-core debate models are permanently unavailable in liveness mode.
	if f.isCore(modelKey) {
		return false
	}
	switch modelKey {
	case "deepseek", "kimi", "gpt", "gemini", "grok":
		return true
	default:
		return false
	}
}

func (f *FaultyAPI) Call(modelKey string, messages []openrouter.Message, maxTokens int) (string, int, int, error) {
	if f.shouldPermanentlyFail(modelKey) {
		return "", 0, 0, fmt.Errorf("simulated permanent crash for %s", modelKey)
	}
	if f.isCore(modelKey) {
		return f.Inner.Call(modelKey, messages, maxTokens)
	}
	if f.randFloat64() < f.Cfg.APIErrorRate {
		return "", 0, 0, fmt.Errorf("simulated API error for %s", modelKey)
	}
	content, pt, ct, err := f.Inner.Call(modelKey, messages, maxTokens)
	if err != nil {
		return content, pt, ct, err
	}
	if f.randFloat64() < f.Cfg.APIEmptyRate {
		return "", pt, ct, nil
	}
	return content, pt, ct, nil
}

func (f *FaultyAPI) CallWithResponseFormat(modelKey string, messages []openrouter.Message, maxTokens int, responseFormat interface{}) (string, int, int, error) {
	if f.shouldPermanentlyFail(modelKey) {
		return "", 0, 0, fmt.Errorf("simulated permanent crash for %s", modelKey)
	}
	if f.isCore(modelKey) {
		return f.Inner.CallWithResponseFormat(modelKey, messages, maxTokens, responseFormat)
	}
	if f.randFloat64() < f.Cfg.APIErrorRate {
		return "", 0, 0, fmt.Errorf("simulated API error for %s", modelKey)
	}
	return f.Inner.CallWithResponseFormat(modelKey, messages, maxTokens, responseFormat)
}

func (f *FaultyAPI) CallDiscoveryStep(messages []openrouter.DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	if f.isCore("opus") {
		return f.Inner.CallDiscoveryStep(messages, tools, maxTokens)
	}
	if f.randFloat64() < f.Cfg.APIErrorRate {
		return "", nil, 0, 0, fmt.Errorf("simulated discovery API error")
	}
	content, toolCalls, pt, ct, err := f.Inner.CallDiscoveryStep(messages, tools, maxTokens)
	if err != nil {
		return content, toolCalls, pt, ct, err
	}
	if f.randFloat64() < f.Cfg.APIEmptyRate {
		return "", nil, pt, ct, nil
	}
	// Maybe corrupt a tool call's arguments
	if len(toolCalls) > 0 && f.randFloat64() < f.Cfg.MalformedToolRate {
		idx := f.randIntn(len(toolCalls))
		toolCalls[idx].Function.Arguments = "{invalid json"
	}
	return content, toolCalls, pt, ct, nil
}

func (f *FaultyAPI) CallWithTools(modelKey string, messages []openrouter.Message, maxTokens int, roundN int, exec openrouter.ToolExecutor, useTools bool, costTracker *openrouter.CostTracker, recordUsage func(int, string, int, int)) (string, string, error) {
	if f.shouldPermanentlyFail(modelKey) {
		return "", "", fmt.Errorf("simulated permanent crash for %s", modelKey)
	}
	if f.isCore(modelKey) {
		return f.Inner.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	}
	if f.randFloat64() < f.Cfg.APIErrorRate {
		return "", "", fmt.Errorf("simulated tool API error for %s", modelKey)
	}
	content, reasoning, err := f.Inner.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	if err != nil {
		return content, reasoning, err
	}
	if f.randFloat64() < f.Cfg.APIEmptyRate {
		return "", reasoning, nil
	}
	return content, reasoning, nil
}

// --- FaultyFS wraps a FS with fault injection ---

// FaultyFS decorates a FS with random fault injection.
type FaultyFS struct {
	Inner FS
	Cfg   FaultConfig
	Rng   *rand.Rand
	mu    sync.Mutex // protects Rng (not goroutine-safe)
}

func (f *FaultyFS) isLiveness() bool { return f.Cfg.Mode == FaultModeLiveness }

func (f *FaultyFS) randFloat64() float64 {
	f.mu.Lock()
	v := f.Rng.Float64()
	f.mu.Unlock()
	return v
}

func (f *FaultyFS) ReadFile(path string) ([]byte, error) {
	if f.isLiveness() {
		return f.Inner.ReadFile(path)
	}
	if f.randFloat64() < f.Cfg.FSReadErrorRate {
		return nil, fmt.Errorf("simulated read error for %s", path)
	}
	return f.Inner.ReadFile(path)
}

func (f *FaultyFS) WriteFile(path string, data []byte, perm os.FileMode) error {
	if f.isLiveness() {
		return f.Inner.WriteFile(path, data, perm)
	}
	if f.randFloat64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated write error for %s", path)
	}
	return f.Inner.WriteFile(path, data, perm)
}

func (f *FaultyFS) AppendFile(path string, data []byte, perm os.FileMode) error {
	if f.isLiveness() {
		return f.Inner.AppendFile(path, data, perm)
	}
	if f.randFloat64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated append error for %s", path)
	}
	return f.Inner.AppendFile(path, data, perm)
}

func (f *FaultyFS) MkdirAll(path string, perm os.FileMode) error {
	if f.isLiveness() {
		return f.Inner.MkdirAll(path, perm)
	}
	if f.randFloat64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated mkdir error for %s", path)
	}
	return f.Inner.MkdirAll(path, perm)
}

func (f *FaultyFS) Stat(path string) (os.FileInfo, error)  { return f.Inner.Stat(path) }
func (f *FaultyFS) Lstat(path string) (os.FileInfo, error) { return f.Inner.Lstat(path) }
func (f *FaultyFS) Readlink(path string) (string, error)   { return f.Inner.Readlink(path) }
