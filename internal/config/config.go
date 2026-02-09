package config

import (
	"os"

	"github.com/iota-uz/warroom2/internal/keychain"
)

var Models = map[string]string{
	"deepseek":   "deepseek/deepseek-v3.2",
	"kimi":       "moonshotai/kimi-k2.5",
	"gpt":        "openai/gpt-5.2",
	"opus":       "anthropic/claude-opus-4.6",
	"gemini":     "google/gemini-3-pro-preview",
	"grok":       "x-ai/grok-4",
	"sonar":      SonarModel,
	"moderator":  ModeratorModel,
	"summarizer": SummarizerModel,
}

const ModeratorModel = "google/gemini-3-flash-preview"
const SummarizerModel = "anthropic/claude-sonnet-4.5"
const SonarModel = "perplexity/sonar-pro"

// ModelColors maps model keys to ANSI 256 color codes for lipgloss styling.
var ModelColors = map[string]string{
	"deepseek": "75",  // blue
	"kimi":     "80",  // cyan
	"gpt":      "114", // green
	"opus":     "177", // purple
	"gemini":   "222", // gold
	"grok":     "203", // red/salmon
}

// ModelPricing: input $/1M, output $/1M
var ModelPricing = map[string][2]float64{
	"deepseek/deepseek-v3.2":        {0.25, 0.38},
	"moonshotai/kimi-k2.5":          {0.45, 2.50},
	"openai/gpt-5.2":                {1.75, 14.00},
	"anthropic/claude-opus-4.6":     {5.00, 25.00},
	"google/gemini-3-pro-preview":   {2.00, 12.00},
	"x-ai/grok-4":                   {3.00, 15.00},
	"google/gemini-3-flash-preview": {0.15, 0.60},
	"perplexity/sonar-pro":          {1.00, 5.00},
	"anthropic/claude-sonnet-4.5":   {3.00, 15.00},
}

// ModelConfig: max_tokens per model
var ModelConfig = map[string]int{
	"deepseek/deepseek-v3.2":        65536,
	"moonshotai/kimi-k2.5":          65535,
	"openai/gpt-5.2":                128000,
	"anthropic/claude-opus-4.6":     64000,
	"google/gemini-3-pro-preview":   65536,
	"x-ai/grok-4":                   128000,
	"google/gemini-3-flash-preview": 8192,
	"anthropic/claude-sonnet-4.5":   8192,
}

// NativeSearchProviders get built-in web search; others use warroom_search.
var NativeSearchProviders = map[string]bool{
	"openai/gpt-5.2":            true,
	"anthropic/claude-opus-4.6": true,
	"x-ai/grok-4":               true,
}

// RoundNames maps round index to display name (RESEARCH, PITCH, etc.).
var RoundNames = map[int]string{
	0: "RESEARCH",
	1: "PITCH",
	2: "CHALLENGE",
	3: "CONVERGENCE",
	4: "SYNTHESIS",
	5: "FINAL VOTE",
}

// SpeakingOrderByRound is the speaker order per round (used for resume and deterministic output).
var SpeakingOrderByRound = [][]string{
	{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
	{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
	{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
	{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
	{"gpt", "opus"},
	{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
}


// APIKey returns the OpenRouter API key from OPENROUTER_API_KEY env first,
// then from the system keyring (macOS Keychain) if not set.
// If getenv is nil, os.Getenv is used.
func APIKey(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if k := getenv("OPENROUTER_API_KEY"); k != "" {
		return k
	}
	return keychain.GetOpenRouterAPIKey()
}

func HasNativeSearch(modelID string) bool { return NativeSearchProviders[modelID] }
