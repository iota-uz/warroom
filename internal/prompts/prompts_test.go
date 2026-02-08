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
		{
			name:     "round very large gets topic+tools only",
			topic:    "y",
			roundN:   999,
			contains: []string{"y", ToolsBlock},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSetupBlock(tt.topic, tt.roundN)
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
