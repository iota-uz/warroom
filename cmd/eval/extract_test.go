package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanAnswer(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"  42  ", "42"},
		{"42.", "42"},
		{"answer,", "answer"},
		{"  hello!  ", "hello"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, cleanAnswer(tt.input))
		})
	}
}

func TestBuildAnalysisText(t *testing.T) {
	results := map[int]map[string]string{
		0: {
			"gpt":    "GPT says 125",
			"gemini": "Gemini says 125",
		},
		1: {
			"gpt": "Pitch content (should be ignored)",
		},
	}
	text := buildAnalysisText(results)
	// Should contain Round 0 responses only, sorted by key.
	assert.Contains(t, text, "--- gemini ---")
	assert.Contains(t, text, "--- gpt ---")
	assert.Contains(t, text, "Gemini says 125")
	assert.Contains(t, text, "GPT says 125")
	assert.NotContains(t, text, "Pitch content")
	// gemini should come before gpt (sorted).
	assert.Less(t,
		len(text[:findIndex(text, "gemini")]),
		len(text[:findIndex(text, "gpt")]),
	)
}

func TestBuildAnalysisText_Empty(t *testing.T) {
	assert.Empty(t, buildAnalysisText(nil))
	assert.Empty(t, buildAnalysisText(map[int]map[string]string{}))
	assert.Empty(t, buildAnalysisText(map[int]map[string]string{1: {"gpt": "only round 1"}}))
}

func TestExtractAnswer_EmptyRoundResults(t *testing.T) {
	q := DatasetQuestion{Question: "What is 5*25?", GroundTruth: "125"}
	got := ExtractAnswer(q, nil)
	assert.Empty(t, got)
}

func TestExtractAnswer_EmptyRoundResults_MC(t *testing.T) {
	q := DatasetQuestion{
		Question:    "Which is correct?",
		Choices:     map[string]string{"A": "foo", "B": "bar"},
		GroundTruth: "A",
	}
	got := ExtractAnswer(q, nil)
	assert.Empty(t, got)
}

// findIndex returns the byte index of substr in s, or len(s) if not found.
func findIndex(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return len(s)
}
