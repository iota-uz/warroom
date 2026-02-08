package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHasNativeSearch(t *testing.T) {
	tests := []struct {
		name     string
		modelID  string
		expected bool
	}{
		{"gpt has native search", "openai/gpt-5.2", true},
		{"opus has native search", "anthropic/claude-opus-4.6", true},
		{"grok has native search", "x-ai/grok-4", true},
		{"deepseek no native search", "deepseek/deepseek-v3.2", false},
		{"kimi no native search", "moonshotai/kimi-k2.5", false},
		{"gemini no native search", "google/gemini-3-pro-preview", false},
		{"moderator no native search", ModeratorModel, false},
		{"unknown empty no native search", "", false},
		{"unknown model no native search", "unknown/provider", false},
		// Adversarial: edge cases
		{"empty model ID", "", false},
		{"model ID with slash only", "/", false},
		{"substring of real ID", "openai/gpt-5.2.fake", false},
		{"prefix only", "openai/", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, HasNativeSearch(tt.modelID), "HasNativeSearch(%q)", tt.modelID)
		})
	}
}
