package debate

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsToolCallGarbage(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"empty", "", true},
		{"whitespace", "   \n  ", true},
		{"pure JSON", `{"name": "warroom_search", "arguments": {"query": "test"}}`, true},
		{"tool call with no prose", `{"name": "calculate", "arguments": {"expression": "1+1"}}` + "\n" + `{"name": "warroom_search"}`, true},
		{"valid prose", strings.Repeat("This is a detailed analysis of the market conditions. ", 30), false},
		{"short JSON-heavy", `{{{{}}}}"":""`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsToolCallGarbage(tt.content))
		})
	}
}

func TestIsSynthesisGarbage(t *testing.T) {
	assert.True(t, IsSynthesisGarbage(""))
	assert.True(t, IsSynthesisGarbage("too short"))
	assert.False(t, IsSynthesisGarbage(strings.Repeat("Detailed synthesis plan with specific steps. ", 20)))
}

func TestIsResponseValid(t *testing.T) {
	assert.False(t, IsResponseValid("", 200, false))
	assert.False(t, IsResponseValid("short", 200, false))
	assert.True(t, IsResponseValid(strings.Repeat("word ", 100), 200, false))
	// With tool used, lower threshold
	assert.True(t, IsResponseValid(strings.Repeat("word ", 25), 200, true))
}

func TestCleanGarbageTokens(t *testing.T) {
	input := "Hello <|im_start|>world<|im_end|> test<|endoftext|>"
	got := CleanGarbageTokens(input)
	assert.Equal(t, "Hello world test", got)
	assert.NotContains(t, got, "<|")
}

func TestStripNudgeLeaks(t *testing.T) {
	input := "Good analysis.\n[MODERATOR]: This is a leaked nudge\nMore content here.\n[AUTO-MODERATOR]: Another leak"
	got := StripNudgeLeaks(input)
	assert.Contains(t, got, "Good analysis.")
	assert.Contains(t, got, "More content here.")
	assert.NotContains(t, got, "[MODERATOR]")
	assert.NotContains(t, got, "[AUTO-MODERATOR]")
}

func TestStripInternalReasoning(t *testing.T) {
	input := "Public content.\n<thinking>Internal chain of thought here</thinking>\nMore public."
	got := StripInternalReasoning(input)
	assert.Contains(t, got, "Public content.")
	assert.Contains(t, got, "More public.")
	assert.NotContains(t, got, "Internal chain")
}

func TestSanitizeResponse(t *testing.T) {
	input := "<|im_start|>Hello\n[MODERATOR]: leaked\n<thinking>secret</thinking>\nGood content<|endoftext|>"
	got := SanitizeResponse(input)
	assert.Contains(t, got, "Hello")
	assert.Contains(t, got, "Good content")
	assert.NotContains(t, got, "<|im_start|>")
	assert.NotContains(t, got, "[MODERATOR]")
	assert.NotContains(t, got, "secret")
}

func TestTruncateContext(t *testing.T) {
	short := "hello"
	assert.Equal(t, short, TruncateContext(short, 100))
	long := strings.Repeat("a", 1000)
	got := TruncateContext(long, 500)
	assert.True(t, len(got) < 600) // 500 + truncation marker
	assert.True(t, strings.HasSuffix(got, "[truncated for context safety]"))
}

func TestNeedsContextSafety(t *testing.T) {
	assert.True(t, NeedsContextSafety("deepseek"))
	assert.True(t, NeedsContextSafety("kimi"))
	assert.False(t, NeedsContextSafety("gpt"))
	assert.False(t, NeedsContextSafety("opus"))
}
