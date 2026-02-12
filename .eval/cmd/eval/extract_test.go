package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractRegex_FinalAnswerTag(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		benchmark string
		expected  string
	}{
		{"simple", "FINAL_ANSWER: 42\n", "gsm8k", "42"},
		{"with equals", "FINAL ANSWER = B\n", "gpqa", "B"},
		{"case insensitive", "final_answer: 100\n", "gsm8k", "100"},
		{"with trailing period", "FINAL_ANSWER: 3.14\nMore text", "math", "3.14"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractRegex(tt.text, tt.benchmark)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractRegex_Boxed(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{"simple", `The answer is \boxed{42}.`, "42"},
		{"fraction", `Result: \boxed{\frac{1}{2}}`, `\frac{1}{2}`},
		{"nested", `\boxed{\sqrt{3+\frac{1}{4}}}`, `\sqrt{3+\frac{1}{4}}`},
		{"multiple boxed", `First \boxed{wrong} then \boxed{right}`, "right"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractRegex(tt.text, "math")
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractBoxed(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{"simple", `\boxed{42}`, "42"},
		{"nested braces", `\boxed{\frac{1}{2}}`, `\frac{1}{2}`},
		{"deeply nested", `\boxed{\sqrt{3+\frac{1}{4}}}`, `\sqrt{3+\frac{1}{4}}`},
		{"no boxed", "no boxed here", ""},
		{"unmatched", `\boxed{unclosed`, ""},
		{"last of many", `\boxed{a} some text \boxed{b}`, "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractBoxed(tt.text)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractRegex_GPQA(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{"letter at end", "The correct choice is B", "B"},
		{"multiple letters", "Option A seems good but actually C is correct", "C"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractRegex(tt.text, "gpqa")
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractRegex_Numeric(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{"integer", "The result is 42", "42"},
		{"decimal", "We get 3.14", "3.14"},
		{"negative", "Answer: -5", "-5"},
		{"last number", "Steps: 1, 2, 3, final: 100", "100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractRegex(tt.text, "gsm8k")
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractRegex_AnswerIs(t *testing.T) {
	text := "After careful analysis, the answer is 256.\nSome more text follows."
	got := extractRegex(text, "gsm8k")
	assert.Equal(t, "256", got)
}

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
	got := ExtractAnswer("What is 5*25?", nil, "gsm8k")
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
