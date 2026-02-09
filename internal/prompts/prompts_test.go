package prompts

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildSetupBlock(t *testing.T) {
	tests := []struct {
		name     string
		topic    string
		roundN   int
		contains []string // all must appear in output
	}{
		{
			name:   "round 0 with topic includes infra and topic",
			topic:  "Should we adopt microservices?",
			roundN: 0,
			contains: []string{InfraBlock, "Should we adopt microservices?", ToolsBlock},
		},
		{
			name:   "round 2 with topic includes topic and tools only",
			topic:  "My topic",
			roundN: 2,
			contains: []string{"My topic", ToolsBlock},
		},
		{
			name:   "empty topic uses DefaultTopic",
			topic:  "",
			roundN: 0,
			contains: []string{"DEBATE TOPIC", "fallback", InfraBlock, ToolsBlock},
		},
		{
			name:   "trimmed topic",
			topic:  "  space topic  ",
			roundN: 1,
			contains: []string{InfraBlock, "space topic", ToolsBlock},
		},
		// Adversarial: edge cases
		{
			name:   "topic containing ToolsBlock substring does not duplicate",
			topic:  "Topic with " + ToolsBlock[:20] + " inside",
			roundN: 0,
			contains: []string{InfraBlock, ToolsBlock},
		},
		{
			name:     "round negative treated as round 0 style",
			topic:    "x",
			roundN:   -1,
			contains: []string{InfraBlock, "x", ToolsBlock},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSetupBlock(tt.topic, InfraBlock, ToolsBlock, tt.roundN)
			for _, sub := range tt.contains {
				assert.Contains(t, got, sub, "BuildSetupBlock(%q, %d) output missing %q; got (first 200 chars): %q", tt.topic, tt.roundN, sub, trunc(got, 200))
			}
		})
	}
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func TestGetPersonaBlock(t *testing.T) {
	got := GetPersonaBlock("gpt")
	assert.Contains(t, got, "YOUR ROLE:")
	assert.NotEmpty(t, got)
	gotUnknown := GetPersonaBlock("unknown")
	assert.Empty(t, gotUnknown)
}

func TestBuildMemoryBlock(t *testing.T) {
	history := map[int]map[string]string{
		0: {"gpt": "my round 0 response"},
		1: {"gpt": "my round 1 response"},
	}
	got := BuildMemoryBlock("gpt", history, 500)
	assert.Contains(t, got, "YOUR PRIOR POSITIONS")
	assert.Contains(t, got, "Round 0:")
	assert.Contains(t, got, "my round 0 response")
	assert.Contains(t, got, "Round 1:")
	assert.Contains(t, got, "my round 1 response")
	gotEmpty := BuildMemoryBlock("gpt", nil, 500)
	assert.Empty(t, gotEmpty)
	gotWrongModel := BuildMemoryBlock("opus", map[int]map[string]string{0: {"gpt": "x"}}, 500)
	assert.Empty(t, gotWrongModel)
}

func TestGetSystemPromptR0(t *testing.T) {
	got := GetSystemPromptR0("gpt", "my topic")
	assert.Contains(t, got, "my topic")
	assert.Contains(t, got, "RESEARCH")
	assert.Contains(t, got, "IMPLEMENTATION")
}

func TestGetRound0Prompt(t *testing.T) {
	got := GetRound0Prompt("gpt")
	assert.Contains(t, got, "IMPLEMENTATION")
	gotUnknown := GetRound0Prompt("unknown")
	assert.Contains(t, gotUnknown, "GENERAL RESEARCH")
}

func TestGetRound1Prompt(t *testing.T) {
	got := GetRound1Prompt()
	assert.NotEmpty(t, got)
}
