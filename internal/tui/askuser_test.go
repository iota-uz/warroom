package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatAnswers(t *testing.T) {
	input := AskInput{
		Questions: []AskQuestion{
			{Question: "Q1?", Header: "H1", Options: []AskOption{{Label: "A", Description: "d"}, {Label: "B", Description: "d"}}},
			{Question: "Q2?", Header: "H2", Options: []AskOption{{Label: "X", Description: "d"}}},
		},
	}
	tests := []struct {
		name   string
		output AskOutput
		want   string
	}{
		{
			name:   "selected indices",
			output: AskOutput{Answers: []AskAnswer{{Selected: []int{0}}, {Selected: []int{0}}}},
			want:   "H1: A\nH2: X",
		},
		{
			name:   "custom text",
			output: AskOutput{Answers: []AskAnswer{{Custom: strPtr("my custom")}, {Selected: []int{0}}}},
			want:   "H1: my custom\nH2: X",
		},
		{
			name:   "no answer",
			output: AskOutput{Answers: []AskAnswer{{Selected: nil, Custom: nil}, {Selected: []int{0}}}},
			want:   "H1: (no answer)\nH2: X",
		},
		{
			name:   "multi-select labels",
			output: AskOutput{Answers: []AskAnswer{{Selected: []int{0, 1}}, {Selected: nil}}},
			want:   "H1: A, B\nH2: (no answer)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatAnswers(input, tt.output)
			assert.Equal(t, tt.want, got)
		})
	}
}

func strPtr(s string) *string { return &s }

// Adversarial tests: edge cases that might break FormatAnswers or AskModel.
func TestFormatAnswers_Adversarial(t *testing.T) {
	input := AskInput{
		Questions: []AskQuestion{
			{Question: "Q?", Header: "H", Options: []AskOption{{Label: "A", Description: "d"}}},
		},
	}
	t.Run("fewer answers than questions", func(t *testing.T) {
		output := AskOutput{Answers: []AskAnswer{}}
		got := FormatAnswers(input, output)
		assert.Empty(t, got)
	})
	t.Run("more answers than questions", func(t *testing.T) {
		output := AskOutput{Answers: []AskAnswer{
			{Selected: []int{0}},
			{Selected: []int{0}},
		}}
		got := FormatAnswers(input, output)
		assert.Contains(t, got, "H: A")
	})
	t.Run("Selected index out of range", func(t *testing.T) {
		output := AskOutput{Answers: []AskAnswer{{Selected: []int{99}}}}
		got := FormatAnswers(input, output)
		assert.True(t, strings.HasPrefix(got, "H: "))
	})
	t.Run("Custom empty string", func(t *testing.T) {
		empty := ""
		output := AskOutput{Answers: []AskAnswer{{Custom: &empty}}}
		got := FormatAnswers(input, output)
		assert.True(t, got == "H: " || got == "H: (no answer)", "empty Custom: got %q", got)
	})
}

func TestNewAskModel_OptionCount(t *testing.T) {
	input := AskInput{
		Questions: []AskQuestion{
			{Question: "Q?", Header: "H", Options: []AskOption{{Label: "A", Description: "d"}, {Label: "B", Description: "d"}}},
		},
	}
	m := NewAskModel(input)
	assert.Equal(t, 3, m.optionCount(0))
}

func TestNewAskModel_AllAnswered_Initial(t *testing.T) {
	input := AskInput{
		Questions: []AskQuestion{
			{Question: "Q?", Header: "H", Options: []AskOption{{Label: "A", Description: "d"}}},
		},
	}
	m := NewAskModel(input)
	assert.False(t, m.allAnswered())
}

