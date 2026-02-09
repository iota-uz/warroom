package sim

import (
	"fmt"
	"math/rand"
	"os"

	"github.com/iota-uz/warroom2/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
)

// FaultConfig controls the probability and types of faults injected during simulation.
type FaultConfig struct {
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
		APIErrorRate:      rng.Float64() * 0.15,
		APIEmptyRate:      rng.Float64() * 0.05,
		MalformedToolRate: rng.Float64() * 0.03,
		FSWriteErrorRate:  rng.Float64() * 0.05,
		FSReadErrorRate:   rng.Float64() * 0.02,
	}
}

// --- FaultyAPI wraps an OpenRouterAPI with fault injection ---

// FaultyAPI decorates an OpenRouterAPI with random fault injection.
type FaultyAPI struct {
	Inner openrouter.OpenRouterAPI
	Cfg   FaultConfig
	Rng   *rand.Rand
}

func (f *FaultyAPI) Call(modelKey string, messages []openrouter.Message, maxTokens int) (string, int, int, error) {
	if f.Rng.Float64() < f.Cfg.APIErrorRate {
		return "", 0, 0, fmt.Errorf("simulated API error for %s", modelKey)
	}
	content, pt, ct, err := f.Inner.Call(modelKey, messages, maxTokens)
	if err != nil {
		return content, pt, ct, err
	}
	if f.Rng.Float64() < f.Cfg.APIEmptyRate {
		return "", pt, ct, nil
	}
	return content, pt, ct, nil
}

func (f *FaultyAPI) CallDiscoveryStep(messages []openrouter.DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	if f.Rng.Float64() < f.Cfg.APIErrorRate {
		return "", nil, 0, 0, fmt.Errorf("simulated discovery API error")
	}
	content, toolCalls, pt, ct, err := f.Inner.CallDiscoveryStep(messages, tools, maxTokens)
	if err != nil {
		return content, toolCalls, pt, ct, err
	}
	if f.Rng.Float64() < f.Cfg.APIEmptyRate {
		return "", nil, pt, ct, nil
	}
	// Maybe corrupt a tool call's arguments
	if len(toolCalls) > 0 && f.Rng.Float64() < f.Cfg.MalformedToolRate {
		idx := f.Rng.Intn(len(toolCalls))
		toolCalls[idx].Function.Arguments = "{invalid json"
	}
	return content, toolCalls, pt, ct, nil
}

func (f *FaultyAPI) CallWithTools(modelKey string, messages []openrouter.Message, maxTokens int, roundN int, exec openrouter.ToolExecutor, useTools bool, costTracker *openrouter.CostTracker, recordUsage func(int, string, int, int)) (string, string, error) {
	if f.Rng.Float64() < f.Cfg.APIErrorRate {
		return "", "", fmt.Errorf("simulated tool API error for %s", modelKey)
	}
	content, reasoning, err := f.Inner.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	if err != nil {
		return content, reasoning, err
	}
	if f.Rng.Float64() < f.Cfg.APIEmptyRate {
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
}

func (f *FaultyFS) ReadFile(path string) ([]byte, error) {
	if f.Rng.Float64() < f.Cfg.FSReadErrorRate {
		return nil, fmt.Errorf("simulated read error for %s", path)
	}
	return f.Inner.ReadFile(path)
}

func (f *FaultyFS) WriteFile(path string, data []byte, perm os.FileMode) error {
	if f.Rng.Float64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated write error for %s", path)
	}
	return f.Inner.WriteFile(path, data, perm)
}

func (f *FaultyFS) AppendFile(path string, data []byte, perm os.FileMode) error {
	if f.Rng.Float64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated append error for %s", path)
	}
	return f.Inner.AppendFile(path, data, perm)
}

func (f *FaultyFS) MkdirAll(path string, perm os.FileMode) error {
	if f.Rng.Float64() < f.Cfg.FSWriteErrorRate {
		return fmt.Errorf("simulated mkdir error for %s", path)
	}
	return f.Inner.MkdirAll(path, perm)
}

func (f *FaultyFS) Stat(path string) (os.FileInfo, error)     { return f.Inner.Stat(path) }
func (f *FaultyFS) Lstat(path string) (os.FileInfo, error)    { return f.Inner.Lstat(path) }
func (f *FaultyFS) Readlink(path string) (string, error)   { return f.Inner.Readlink(path) }
