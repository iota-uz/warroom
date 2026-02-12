package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractAnswer_FinalAnswerTag(t *testing.T) {
	tests := []struct {
		name      string
		verdict   string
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
			got := ExtractAnswer(tt.verdict, tt.benchmark)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractAnswer_Boxed(t *testing.T) {
	tests := []struct {
		name     string
		verdict  string
		expected string
	}{
		{"simple", `The answer is \boxed{42}.`, "42"},
		{"fraction", `Result: \boxed{\frac{1}{2}}`, `\frac{1}{2}`},
		{"nested", `\boxed{\sqrt{3+\frac{1}{4}}}`, `\sqrt{3+\frac{1}{4}}`},
		{"multiple boxed", `First \boxed{wrong} then \boxed{right}`, "right"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractAnswer(tt.verdict, "math")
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

func TestExtractAnswer_GPQA(t *testing.T) {
	tests := []struct {
		name     string
		verdict  string
		expected string
	}{
		{"letter at end", "The correct choice is B", "B"},
		{"multiple letters", "Option A seems good but actually C is correct", "C"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractAnswer(tt.verdict, "gpqa")
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractAnswer_Numeric(t *testing.T) {
	tests := []struct {
		name     string
		verdict  string
		expected string
	}{
		{"integer", "The result is 42", "42"},
		{"decimal", "We get 3.14", "3.14"},
		{"negative", "Answer: -5", "-5"},
		{"last number", "Steps: 1, 2, 3, final: 100", "100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractAnswer(tt.verdict, "gsm8k")
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestExtractAnswer_AnswerIs(t *testing.T) {
	verdict := "After careful analysis, the answer is 256.\nSome more text follows."
	got := ExtractAnswer(verdict, "gsm8k")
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
