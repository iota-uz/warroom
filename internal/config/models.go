package config

import (
	"fmt"
	"sort"
)

// ModelKey is a stable logical model identifier used by the app.
type ModelKey string

// TokenLimits defines context and output limits in tokens.
type TokenLimits struct {
	MaxContext int
	MaxOutput  int
}

// TokenPricing defines costs in USD per 1M tokens.
type TokenPricing struct {
	InputPerM      float64
	OutputPerM     float64
	CacheWritePerM float64
	CacheReadPerM  float64
}

// ModelSpec is the unified model configuration surface.
type ModelSpec struct {
	Key          ModelKey
	ID           string
	Limits       TokenLimits
	Pricing      TokenPricing
	NativeSearch bool
	Color        string
	CheapID      string
	CheapLabel   string
}

// Registry stores read-only model configuration.
type Registry struct {
	catalogByKey map[string]ModelSpec
	profileByID  map[string]ModelSpec
}

// ModelRegistry is the single source of truth for model metadata.
var ModelRegistry = newRegistry()

func newRegistry() *Registry {
	price := func(input, output float64) TokenPricing {
		return TokenPricing{
			InputPerM:      input,
			OutputPerM:     output,
			CacheWritePerM: input,
			CacheReadPerM:  input * 0.1,
		}
	}

	catalogByKey := map[string]ModelSpec{
		"deepseek": {
			Key:        "deepseek",
			ID:         "deepseek/deepseek-v3.2",
			Limits:     TokenLimits{MaxContext: 65536, MaxOutput: 65536},
			Pricing:    price(0.25, 0.38),
			Color:      "75",
			CheapID:    "deepseek/deepseek-v3.2",
			CheapLabel: "",
		},
		"kimi": {
			Key:        "kimi",
			ID:         "moonshotai/kimi-k2.5",
			Limits:     TokenLimits{MaxContext: 131072, MaxOutput: 65535},
			Pricing:    price(0.45, 2.50),
			Color:      "80",
			CheapID:    "moonshotai/kimi-k2.5",
			CheapLabel: "",
		},
		"gpt": {
			Key:          "gpt",
			ID:           "openai/gpt-5.2",
			Limits:       TokenLimits{MaxContext: 400000, MaxOutput: 128000},
			Pricing:      price(1.75, 14.00),
			NativeSearch: true,
			Color:        "114",
			CheapID:      "openai/gpt-5-nano",
			CheapLabel:   "gpt-5-nano",
		},
		"opus": {
			Key:          "opus",
			ID:           "anthropic/claude-opus-4.6",
			Limits:       TokenLimits{MaxContext: 200000, MaxOutput: 64000},
			Pricing:      price(5.00, 25.00),
			NativeSearch: true,
			Color:        "177",
			CheapID:      "anthropic/claude-haiku-4.5",
			CheapLabel:   "haiku-4.5",
		},
		"gemini": {
			Key:        "gemini",
			ID:         "google/gemini-3-pro-preview",
			Limits:     TokenLimits{MaxContext: 262144, MaxOutput: 65536},
			Pricing:    price(2.00, 12.00),
			Color:      "222",
			CheapID:    "google/gemini-3-flash-preview",
			CheapLabel: "flash",
		},
		"grok": {
			Key:          "grok",
			ID:           "x-ai/grok-4",
			Limits:       TokenLimits{MaxContext: 256000, MaxOutput: 128000},
			Pricing:      price(3.00, 15.00),
			NativeSearch: true,
			Color:        "203",
			CheapID:      "x-ai/grok-4.1-fast",
			CheapLabel:   "grok-fast",
		},
		"moderator": {
			Key:        "moderator",
			ID:         "google/gemini-3-flash-preview",
			Limits:     TokenLimits{MaxContext: 1048576, MaxOutput: 8192},
			Pricing:    price(0.15, 0.60),
			CheapID:    "google/gemini-3-flash-preview",
			Color:      "",
			CheapLabel: "",
		},
		"summarizer": {
			Key:        "summarizer",
			ID:         "anthropic/claude-sonnet-4.5",
			Limits:     TokenLimits{MaxContext: 200000, MaxOutput: 8192},
			Pricing:    price(3.00, 15.00),
			CheapID:    "google/gemini-3-flash-preview",
			CheapLabel: "flash",
		},
		"sonar": {
			Key:     "sonar",
			ID:      "perplexity/sonar-pro",
			Limits:  TokenLimits{MaxContext: 200000, MaxOutput: 8192},
			Pricing: price(1.00, 5.00),
			CheapID: "perplexity/sonar-pro",
			Color:   "",
		},
	}

	profileByID := make(map[string]ModelSpec)
	for _, spec := range catalogByKey {
		profileByID[spec.ID] = ModelSpec{ID: spec.ID, Limits: spec.Limits, Pricing: spec.Pricing, NativeSearch: spec.NativeSearch}
	}

	// Register explicit cheap variants with their own limits/pricing.
	profileByID["openai/gpt-5-nano"] = ModelSpec{
		ID:      "openai/gpt-5-nano",
		Limits:  TokenLimits{MaxContext: 400000, MaxOutput: 16384},
		Pricing: price(0.10, 0.40),
	}
	profileByID["anthropic/claude-haiku-4.5"] = ModelSpec{
		ID:      "anthropic/claude-haiku-4.5",
		Limits:  TokenLimits{MaxContext: 200000, MaxOutput: 8192},
		Pricing: price(0.80, 4.00),
	}
	profileByID["x-ai/grok-4.1-fast"] = ModelSpec{
		ID:      "x-ai/grok-4.1-fast",
		Limits:  TokenLimits{MaxContext: 131072, MaxOutput: 32768},
		Pricing: price(0.30, 1.50),
	}

	return &Registry{
		catalogByKey: catalogByKey,
		profileByID:  profileByID,
	}
}

// RuntimeModelKeys returns all canonical runtime model keys in sorted order.
func (r *Registry) RuntimeModelKeys() []string {
	keys := make([]string, 0, len(r.catalogByKey))
	for k := range r.catalogByKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ModelByKey resolves a model key to an active model specification.
func (r *Registry) ModelByKey(key string) (ModelSpec, error) {
	base, ok := r.catalogByKey[key]
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown model key %q", key)
	}

	activeID := Models[key]
	if activeID == "" {
		activeID = base.ID
	}

	profile, ok := r.profileByID[activeID]
	if !ok {
		return ModelSpec{}, fmt.Errorf("unknown model id %q for key %q", activeID, key)
	}

	resolved := base
	resolved.ID = activeID
	resolved.Limits = profile.Limits
	resolved.Pricing = profile.Pricing
	resolved.NativeSearch = profile.NativeSearch
	return resolved, nil
}

// MustModelByKey resolves a model key and panics on error.
func (r *Registry) MustModelByKey(key string) ModelSpec {
	spec, err := r.ModelByKey(key)
	if err != nil {
		panic(err)
	}
	return spec
}

// ModelByID resolves a model ID to a model specification.
func (r *Registry) ModelByID(id string) (ModelSpec, error) {
	if profile, ok := r.profileByID[id]; ok {
		for _, key := range r.RuntimeModelKeys() {
			spec, err := r.ModelByKey(key)
			if err == nil && spec.ID == id {
				profile.Key = spec.Key
				profile.Color = spec.Color
				profile.CheapID = spec.CheapID
				profile.CheapLabel = spec.CheapLabel
				return profile, nil
			}
		}
		return profile, nil
	}
	return ModelSpec{}, fmt.Errorf("unknown model id %q", id)
}

// PricingByID returns pricing for a model ID.
func (r *Registry) PricingByID(id string) (TokenPricing, error) {
	spec, err := r.ModelByID(id)
	if err != nil {
		return TokenPricing{}, err
	}
	return spec.Pricing, nil
}

// MaxOutputByID returns max output tokens for a model ID.
func (r *Registry) MaxOutputByID(id string) (int, error) {
	spec, err := r.ModelByID(id)
	if err != nil {
		return 0, err
	}
	if spec.Limits.MaxOutput <= 0 {
		return 0, fmt.Errorf("model %q has invalid max output", id)
	}
	return spec.Limits.MaxOutput, nil
}

// HasNativeSearchByID returns whether model ID supports native search.
func (r *Registry) HasNativeSearchByID(id string) (bool, error) {
	spec, err := r.ModelByID(id)
	if err != nil {
		return false, err
	}
	return spec.NativeSearch, nil
}

func ModelByKey(key string) (ModelSpec, error) { return ModelRegistry.ModelByKey(key) }
func MustModelByKey(key string) ModelSpec      { return ModelRegistry.MustModelByKey(key) }
func ModelByID(id string) (ModelSpec, error)   { return ModelRegistry.ModelByID(id) }
func PricingByID(id string) (TokenPricing, error) {
	return ModelRegistry.PricingByID(id)
}
func MaxOutputByID(id string) (int, error) { return ModelRegistry.MaxOutputByID(id) }
func HasNativeSearchByID(id string) (bool, error) {
	return ModelRegistry.HasNativeSearchByID(id)
}

// RuntimeModelKeys returns canonical runtime model keys.
func RuntimeModelKeys() []string { return ModelRegistry.RuntimeModelKeys() }

// ModelIDForKey resolves key -> active model ID. Returns empty string for unknown keys.
func ModelIDForKey(key string) string {
	spec, err := ModelByKey(key)
	if err != nil {
		return ""
	}
	return spec.ID
}

// ModelKeyForID resolves model ID -> key when present in runtime keys.
func ModelKeyForID(id string) (string, error) {
	spec, err := ModelByID(id)
	if err != nil {
		return "", err
	}
	if spec.Key == "" {
		return "", fmt.Errorf("model id %q has no runtime key", id)
	}
	return string(spec.Key), nil
}

// CheapLabelForKey returns the configured cheap-mode label for a key.
func CheapLabelForKey(key string) string {
	spec, err := ModelByKey(key)
	if err != nil {
		return ""
	}
	return spec.CheapLabel
}

// ColorForKey returns configured model color for a key.
func ColorForKey(key string) string {
	spec, err := ModelByKey(key)
	if err != nil {
		return ""
	}
	return spec.Color
}

// PricingAdapter provides debate.PricingProvider backed by registry pricing.
type PricingAdapter struct{}

func (PricingAdapter) PriceForModel(modelID string) (float64, float64) {
	pricing, err := PricingByID(modelID)
	if err != nil {
		return 2.0, 10.0
	}
	return pricing.InputPerM, pricing.OutputPerM
}
