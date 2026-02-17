package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeModelKeysCoverage(t *testing.T) {
	initializeCompatibilityMaps()
	expected := []string{"deepseek", "gemini", "gpt", "grok", "kimi", "moderator", "opus", "sonar", "summarizer"}
	assert.Equal(t, expected, RuntimeModelKeys())
}

func TestModelByKey_HasExplicitMetadata(t *testing.T) {
	initializeCompatibilityMaps()
	for _, key := range RuntimeModelKeys() {
		spec, err := ModelByKey(key)
		require.NoError(t, err)
		assert.NotEmpty(t, spec.ID)
		assert.Greater(t, spec.Limits.MaxContext, 0)
		assert.Greater(t, spec.Limits.MaxOutput, 0)
		assert.GreaterOrEqual(t, spec.Pricing.InputPerM, 0.0)
		assert.GreaterOrEqual(t, spec.Pricing.OutputPerM, 0.0)
		assert.GreaterOrEqual(t, spec.Pricing.CacheWritePerM, 0.0)
		assert.GreaterOrEqual(t, spec.Pricing.CacheReadPerM, 0.0)
	}
}

func TestModelKeyIDRoundTrip(t *testing.T) {
	initializeCompatibilityMaps()
	for _, key := range RuntimeModelKeys() {
		spec, err := ModelByKey(key)
		require.NoError(t, err)

		byID, err := ModelByID(spec.ID)
		require.NoError(t, err)
		assert.Equal(t, spec.ID, byID.ID)

		resolvedKey, err := ModelKeyForID(spec.ID)
		require.NoError(t, err)
		assert.Equal(t, key, resolvedKey)
	}
}

func TestStrictLookupsRejectUnknowns(t *testing.T) {
	initializeCompatibilityMaps()
	_, err := ModelByKey("does-not-exist")
	require.Error(t, err)

	_, err = ModelByID("unknown/provider")
	require.Error(t, err)

	_, err = PricingByID("unknown/provider")
	require.Error(t, err)

	_, err = MaxOutputByID("unknown/provider")
	require.Error(t, err)

	_, err = HasNativeSearchByID("unknown/provider")
	require.Error(t, err)
}

func TestCompatibilityMapsDerivedFromRegistry(t *testing.T) {
	initializeCompatibilityMaps()

	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		assert.Equal(t, spec.ID, Models[key])
		assert.Equal(t, spec.CheapID, CheapModels[key])
		if spec.CheapLabel != "" {
			assert.Equal(t, spec.CheapLabel, CheapDisplayLabels[key])
		}
		if spec.Color != "" {
			assert.Equal(t, spec.Color, ModelColors[key])
		}

		pricing, err := PricingByID(spec.ID)
		require.NoError(t, err)
		assert.Equal(t, [2]float64{pricing.InputPerM, pricing.OutputPerM}, ModelPricing[spec.ID])

		maxOutput, err := MaxOutputByID(spec.ID)
		require.NoError(t, err)
		assert.Equal(t, maxOutput, ModelConfig[spec.ID])
	}
}

func TestApplyCheapMode_UsesCheapIDs(t *testing.T) {
	initializeCompatibilityMaps()
	ApplyCheapMode()

	for _, key := range RuntimeModelKeys() {
		spec := MustModelByKey(key)
		assert.Equal(t, CheapModels[key], spec.ID)
	}
}

func TestNativeSearchFlags(t *testing.T) {
	initializeCompatibilityMaps()
	checks := map[string]bool{
		"openai/gpt-5.2":                true,
		"anthropic/claude-opus-4.6":     true,
		"x-ai/grok-4":                   true,
		"deepseek/deepseek-v3.2":        false,
		"moonshotai/kimi-k2.5":          false,
		"google/gemini-3-pro-preview":   false,
		"google/gemini-3-flash-preview": false,
	}

	for modelID, expected := range checks {
		has, err := HasNativeSearchByID(modelID)
		require.NoError(t, err)
		assert.Equal(t, expected, has)
	}
}
