package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHasNativeSearchByID(t *testing.T) {
	tests := []struct {
		name        string
		modelID     string
		expected    bool
		expectError bool
	}{
		{"gpt has native search", "openai/gpt-5.2", true, false},
		{"opus has native search", "anthropic/claude-opus-4.6", true, false},
		{"grok has native search", "x-ai/grok-4", true, false},
		{"deepseek no native search", "deepseek/deepseek-v3.2", false, false},
		{"kimi no native search", "moonshotai/kimi-k2.5", false, false},
		{"gemini no native search", "google/gemini-3-pro-preview", false, false},
		{"moderator no native search", ModeratorModel, false, false},
		{"empty model ID", "", false, true},
		{"unknown model returns error", "unknown/provider", false, true},
		{"model ID with slash only", "/", false, true},
		{"substring of real ID", "openai/gpt-5.2.fake", false, true},
		{"prefix only", "openai/", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			has, err := HasNativeSearchByID(tt.modelID)
			if tt.expectError {
				assert.Error(t, err, "HasNativeSearchByID(%q) should return an error", tt.modelID)
			} else {
				assert.NoError(t, err, "HasNativeSearchByID(%q) should not return an error", tt.modelID)
				assert.Equal(t, tt.expected, has, "HasNativeSearchByID(%q)", tt.modelID)
			}
		})
	}
}
