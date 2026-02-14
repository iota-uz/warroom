package config

import (
	"os"

	"github.com/iota-uz/warroom/internal/keychain"
)

// TODO: remove compatibility shims after all call sites migrate to ModelRegistry APIs.

// Deprecated: use MustModelByKey("moderator").ID instead.
var ModeratorModel = MustModelByKey("moderator").ID

// Deprecated: use MustModelByKey("summarizer").ID instead.
var SummarizerModel = MustModelByKey("summarizer").ID

// Deprecated: use MustModelByKey("sonar").ID instead.
var SonarModel = MustModelByKey("sonar").ID

// Deprecated: use ModelByKey and RuntimeModelKeys instead.
var Models = map[string]string{}

// Deprecated: use ModelByKey(...).CheapID instead.
var CheapModels = map[string]string{}

// Deprecated: use CheapLabelForKey instead.
var CheapDisplayLabels = map[string]string{}

// Deprecated: use ColorForKey or ModelByKey(...).Color instead.
var ModelColors = map[string]string{}

// Deprecated: use PricingByID instead.
var ModelPricing = map[string][2]float64{}

// Deprecated: use MaxOutputByID instead.
var ModelConfig = map[string]int{}

// Deprecated: use HasNativeSearchByID instead.
var NativeSearchProviders = map[string]bool{}

func init() {
	initializeCompatibilityMaps()
}

func initializeCompatibilityMaps() {
	ModeratorModel = ModelRegistry.catalogByKey["moderator"].ID
	SummarizerModel = ModelRegistry.catalogByKey["summarizer"].ID
	SonarModel = ModelRegistry.catalogByKey["sonar"].ID

	Models = make(map[string]string)
	CheapModels = make(map[string]string)
	CheapDisplayLabels = make(map[string]string)
	ModelColors = make(map[string]string)
	ModelPricing = make(map[string][2]float64)
	ModelConfig = make(map[string]int)
	NativeSearchProviders = make(map[string]bool)

	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		Models[key] = spec.ID
		CheapModels[key] = spec.CheapID
		if spec.CheapLabel != "" {
			CheapDisplayLabels[key] = spec.CheapLabel
		}
		if spec.Color != "" {
			ModelColors[key] = spec.Color
		}
	}

	for id, p := range allPricingByID() {
		ModelPricing[id] = [2]float64{p.InputPerM, p.OutputPerM}
	}
	for id, maxOutput := range allMaxOutputByID() {
		ModelConfig[id] = maxOutput
	}
	for id, hasNativeSearch := range allNativeSearchByID() {
		if hasNativeSearch {
			NativeSearchProviders[id] = true
		}
	}
}

func allPricingByID() map[string]TokenPricing {
	out := make(map[string]TokenPricing)
	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		out[spec.ID] = spec.Pricing
		cheapSpec, err := ModelByID(spec.CheapID)
		if err == nil {
			out[cheapSpec.ID] = cheapSpec.Pricing
		}
	}
	return out
}

func allMaxOutputByID() map[string]int {
	out := make(map[string]int)
	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		out[spec.ID] = spec.Limits.MaxOutput
		cheapSpec, err := ModelByID(spec.CheapID)
		if err == nil {
			out[cheapSpec.ID] = cheapSpec.Limits.MaxOutput
		}
	}
	return out
}

func allNativeSearchByID() map[string]bool {
	out := make(map[string]bool)
	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		out[spec.ID] = spec.NativeSearch
		cheapSpec, err := ModelByID(spec.CheapID)
		if err == nil {
			out[cheapSpec.ID] = cheapSpec.NativeSearch
		}
	}
	return out
}

// ApplyCheapMode replaces model IDs with their cheap alternatives.
func ApplyCheapMode() {
	for k, v := range CheapModels {
		Models[k] = v
	}
	ModeratorModel = ModelIDForKey("moderator")
	SummarizerModel = ModelIDForKey("summarizer")
	SonarModel = ModelIDForKey("sonar")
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

// Deprecated: use HasNativeSearchByID for strict lookup behavior.
func HasNativeSearch(modelID string) bool {
	has, err := HasNativeSearchByID(modelID)
	if err != nil {
		return false
	}
	return has
}
