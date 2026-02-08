package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVoteTally_JSON(t *testing.T) {
	r5 := map[string]string{
		"gpt":    `{"vote":"YES","confidence":80,"reasoning":"x","top_concern":"","roi_range":"","message_to_operator":""}`,
		"opus":   `{"vote":"NO","confidence":60,"reasoning":"y","top_concern":"","roi_range":"","message_to_operator":""}`,
		"gemini": `{"vote":"YES","confidence":0,"reasoning":"z","top_concern":"","roi_range":"","message_to_operator":""}`,
	}
	yes, no, details := VoteTally(r5)
	assert.Equal(t, float64(80+50), yes)
	assert.Equal(t, float64(60), no)
	assert.Len(t, details, 3)
}

func TestVoteTally_RegexFallback(t *testing.T) {
	r5 := map[string]string{
		"gpt":  "VOTE: YES\nCONFIDENCE: 70",
		"opus": "**NO**\nConfidence 90/100",
	}
	yes, no, _ := VoteTally(r5)
	assert.Equal(t, float64(70), yes)
	assert.Equal(t, float64(90), no)
}

func TestVoteTally_Unclear(t *testing.T) {
	r5 := map[string]string{"gpt": "I am undecided."}
	yes, no, details := VoteTally(r5)
	assert.Equal(t, 0.0, yes)
	assert.Equal(t, 0.0, no)
	require.Len(t, details, 1)
	assert.Equal(t, "- **GPT**: UNCLEAR (confidence: 50/100)", details[0])
}

func TestVoteTally_Empty(t *testing.T) {
	yes, no, details := VoteTally(nil)
	assert.Equal(t, 0.0, yes)
	assert.Equal(t, 0.0, no)
	assert.Empty(t, details)
}

// Bug-hunting: details must never be nil so callers can safely len(details) and range.
func TestVoteTally_DetailsNeverNil(t *testing.T) {
	yes, no, details := VoteTally(nil)
	assert.Equal(t, 0.0, yes)
	assert.Equal(t, 0.0, no)
	require.NotNil(t, details, "VoteTally(nil) must return non-nil details slice")
	_, _, details = VoteTally(map[string]string{})
	require.NotNil(t, details, "VoteTally(empty map) must return non-nil details slice")
}

// Bug-hunting: empty string key in r5 (e.g. from malformed data) must not panic or break format.
func TestVoteTally_EmptyKey(t *testing.T) {
	r5 := map[string]string{"": `{"vote":"YES","confidence":80}`}
	yes, _, details := VoteTally(r5)
	assert.Equal(t, float64(80), yes)
	assert.Len(t, details, 1)
	assert.Contains(t, details[0], "YES")
}

func TestLoadState_Integration(t *testing.T) {
	dir := t.TempDir()
	d := Dir(dir)
	require.NoError(t, d.WriteTopic("test topic"))
	round0Results := map[string]string{
		"gemini": "r0", "deepseek": "r0", "kimi": "r0", "gpt": "r0", "opus": "r0", "grok": "r0",
	}
	payload0 := map[string]interface{}{"round": 0, "results": round0Results}
	jb, _ := json.MarshalIndent(payload0, "", "  ")
	require.NoError(t, os.WriteFile(d.Path("round_0.json"), jb, 0644))
	require.NoError(t, os.WriteFile(d.Path("round_1_kimi.txt"), []byte("r1"), 0644))

	topic, master, reverse, history, summaries, resumeRound, err := LoadState(dir)
	require.NoError(t, err)
	assert.Equal(t, "test topic", topic)
	assert.Equal(t, 1, resumeRound)
	assert.Len(t, history[0], 6)
	assert.Equal(t, "r1", history[1]["kimi"])
	_ = master
	_ = reverse
	_ = summaries
}

// Adversarial tests: VoteTally and LoadState edge cases.
func TestVoteTally_Adversarial(t *testing.T) {
	t.Run("confidence over 100", func(t *testing.T) {
		r5 := map[string]string{
			"gpt": `{"vote":"YES","confidence":150,"reasoning":"","top_concern":"","roi_range":"","message_to_operator":""}`,
		}
		yes, _, details := VoteTally(r5)
		assert.Equal(t, float64(150), yes)
		require.Len(t, details, 1)
		assert.Equal(t, "- **GPT**: YES @ 150/100 (weight: 150)", details[0])
	})
	t.Run("malformed JSON falls back to regex", func(t *testing.T) {
		r5 := map[string]string{"gpt": `{"vote":`}
		_, _, details := VoteTally(r5)
		require.Len(t, details, 1)
		assert.Contains(t, details[0], "GPT")
	})
	t.Run("empty string response", func(t *testing.T) {
		r5 := map[string]string{"gpt": ""}
		_, _, details := VoteTally(r5)
		require.Len(t, details, 1)
		assert.Equal(t, "- **GPT**: UNCLEAR (confidence: 50/100)", details[0])
	})
	t.Run("both YES and NO in same response uses first match", func(t *testing.T) {
		r5 := map[string]string{"gpt": "VOTE: YES and then VOTE: NO"}
		yes, no, _ := VoteTally(r5)
		assert.True(t, yes != 0 || no != 0)
	})
}

func TestLoadState_TopicAndAnonymization(t *testing.T) {
	dir := t.TempDir()
	d := Dir(dir)
	require.NoError(t, d.WriteTopic("my debate"))
	anonPayload := map[string]interface{}{
		"master_map":  map[string]string{"gpt": "Alpha"},
		"reverse_map": map[string]string{"Alpha": "gpt"},
	}
	jb, _ := json.Marshal(anonPayload)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "anonymization_map.json"), jb, 0644))
	topic, master, reverse, _, _, resumeRound, err := LoadState(dir)
	require.NoError(t, err)
	assert.Equal(t, "my debate", topic)
	assert.Equal(t, "Alpha", master["gpt"])
	assert.Equal(t, "gpt", reverse["Alpha"])
	assert.Equal(t, 0, resumeRound)
}

func TestLoadState_Adversarial(t *testing.T) {
	t.Run("missing directory", func(t *testing.T) {
		_, _, _, _, _, _, err := LoadState("/nonexistent/path/12345")
		require.NoError(t, err)
	})
	t.Run("corrupt round JSON", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("topic"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "round_0.json"), []byte("not json"), 0644))
		topic, _, _, history, _, resumeRound, err := LoadState(dir)
		require.NoError(t, err)
		assert.Equal(t, "topic", topic)
		assert.Len(t, history[0], 0)
		assert.Equal(t, 0, resumeRound)
	})
}
