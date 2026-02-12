package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultFormat_RoundCount(t *testing.T) {
	f := DefaultFormat{}
	assert.Equal(t, 6, f.RoundCount())
}

func TestDefaultFormat_RoundNames(t *testing.T) {
	f := DefaultFormat{}
	expected := map[int]string{
		0: "RESEARCH",
		1: "PITCH",
		2: "CHALLENGE",
		3: "CONVERGENCE",
		4: "SYNTHESIS",
		5: "FINAL VOTE",
	}
	for round, name := range expected {
		assert.Equal(t, name, f.RoundName(round), "round %d", round)
	}
	assert.Equal(t, "UNKNOWN", f.RoundName(99))
	assert.Equal(t, "UNKNOWN", f.RoundName(-1))
}

func TestDefaultFormat_SpeakingOrder(t *testing.T) {
	f := DefaultFormat{}

	// Rounds 0-3, 5 have 6 speakers; round 4 has 2.
	for _, round := range []int{0, 1, 2, 3, 5} {
		order := f.SpeakingOrder(round)
		assert.Len(t, order, 6, "round %d should have 6 speakers", round)
	}
	assert.Len(t, f.SpeakingOrder(4), 2, "round 4 (SYNTHESIS) should have 2 speakers")

	// Out of bounds returns nil.
	assert.Nil(t, f.SpeakingOrder(-1))
	assert.Nil(t, f.SpeakingOrder(6))
}

func TestDefaultFormat_SpeakingOrder_AllModelsRepresented(t *testing.T) {
	f := DefaultFormat{}
	allKeys := map[string]bool{}
	for _, k := range f.DebaterKeys() {
		allKeys[k] = true
	}

	for _, round := range []int{0, 1, 2, 3, 5} {
		seen := map[string]bool{}
		for _, k := range f.SpeakingOrder(round) {
			seen[k] = true
		}
		assert.Equal(t, allKeys, seen, "round %d should include all debater keys", round)
	}
}

func TestDefaultFormat_SpeakingOrder_DifferentPerRound(t *testing.T) {
	f := DefaultFormat{}
	// Rounds should have different orders to avoid position bias.
	r0 := f.SpeakingOrder(0)
	r1 := f.SpeakingOrder(1)
	assert.NotEqual(t, r0, r1, "round 0 and 1 should have different speaking orders")
}

func TestDefaultFormat_MaxTokens(t *testing.T) {
	f := DefaultFormat{}
	assert.Equal(t, 16000, f.MaxTokens(0))
	assert.Equal(t, 16000, f.MaxTokens(4))
	assert.Equal(t, 4000, f.MaxTokens(5), "FINAL VOTE round should have lower token limit")
}

func TestDefaultFormat_UseTools(t *testing.T) {
	f := DefaultFormat{}
	// Rounds 0-4: tools enabled. Round 5: tools disabled.
	for round := 0; round <= 4; round++ {
		assert.True(t, f.UseTools(round), "round %d should use tools", round)
	}
	assert.False(t, f.UseTools(5), "FINAL VOTE should not use tools")
	assert.False(t, f.UseTools(-1))
}

func TestDefaultFormat_DebaterKeys(t *testing.T) {
	f := DefaultFormat{}
	keys := f.DebaterKeys()
	assert.Len(t, keys, 6)
	expected := []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
	assert.Equal(t, expected, keys)
}

func TestDefaultFormat_ModelID(t *testing.T) {
	f := DefaultFormat{}
	// All debater keys should resolve to non-empty model IDs.
	for _, key := range f.DebaterKeys() {
		id := f.ModelID(key)
		assert.NotEmpty(t, id, "model ID for %q should not be empty", key)
	}
}

func TestDefaultFormat_ModelColor(t *testing.T) {
	f := DefaultFormat{}
	for _, key := range f.DebaterKeys() {
		color := f.ModelColor(key)
		assert.NotEmpty(t, color, "color for %q should not be empty", key)
	}
	assert.Equal(t, "", f.ModelColor("nonexistent"))
}

func TestDefaultFormat_ModeratorAndSummarizer(t *testing.T) {
	f := DefaultFormat{}
	assert.NotEmpty(t, f.ModeratorModelID())
	assert.NotEmpty(t, f.SummarizerModelID())
}

// Test that DefaultFormat satisfies both narrow interfaces.
var _ DebateStructure = DefaultFormat{}
var _ ModelRegistry = DefaultFormat{}
var _ Format = DefaultFormat{}

// --- PresetFormat tests ---

// stubStructure is a minimal DebateStructure for testing PresetFormat composition.
type stubStructure struct {
	roundCount int
	order      []string
}

func (s stubStructure) RoundCount() int              { return s.roundCount }
func (s stubStructure) RoundName(int) string          { return "TEST" }
func (s stubStructure) SpeakingOrder(int) []string    { return s.order }
func (s stubStructure) MaxTokens(int) int             { return 8000 }
func (s stubStructure) UseTools(int) bool             { return false }

func TestPresetFormat_DelegatesStructure(t *testing.T) {
	stub := stubStructure{roundCount: 3, order: []string{"a", "b"}}
	pf := NewPresetFormat(stub)

	assert.Equal(t, 3, pf.RoundCount())
	assert.Equal(t, "TEST", pf.RoundName(0))
	assert.Equal(t, []string{"a", "b"}, pf.SpeakingOrder(0))
	assert.Equal(t, 8000, pf.MaxTokens(0))
	assert.False(t, pf.UseTools(0))
}

func TestPresetFormat_ProvidesModelRegistry(t *testing.T) {
	stub := stubStructure{roundCount: 1}
	pf := NewPresetFormat(stub)

	// ModelRegistry methods should work (backed by config).
	assert.Len(t, pf.DebaterKeys(), 6)
	assert.NotEmpty(t, pf.ModelID("gpt"))
	assert.NotEmpty(t, pf.ModelColor("opus"))
	assert.NotEmpty(t, pf.ModeratorModelID())
	assert.NotEmpty(t, pf.SummarizerModelID())
}

// Compile-time interface checks.
var _ Format = PresetFormat{}
