package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iota-uz/warroom/internal/sim"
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
	require.NotNil(t, details, "details must be non-nil for safe len/range")
	assert.Empty(t, details)
}

func TestVoteTally_EmptyKey(t *testing.T) {
	r5 := map[string]string{"": `{"vote":"YES","confidence":80}`}
	yes, _, details := VoteTally(r5)
	assert.Equal(t, float64(80), yes)
	assert.Len(t, details, 1)
	assert.Contains(t, details[0], "YES")
}

func TestVoteTally_BetPass_JSON(t *testing.T) {
	r5 := map[string]string{
		"gpt":    `{"vote":"BET","confidence":85,"reasoning":"x","top_concern":"","roi_range":"","message_to_operator":""}`,
		"opus":   `{"vote":"PASS","confidence":70,"reasoning":"y","top_concern":"","roi_range":"","message_to_operator":""}`,
		"gemini": `{"vote":"BET","confidence":60,"reasoning":"z","top_concern":"","roi_range":"","message_to_operator":""}`,
	}
	yes, no, details := VoteTally(r5)
	assert.Equal(t, float64(85+60), yes)
	assert.Equal(t, float64(70), no)
	assert.Len(t, details, 3)
	for _, d := range details {
		assert.True(t, strings.Contains(d, "BET") || strings.Contains(d, "PASS"), "detail should contain BET or PASS: "+d)
	}
}

func TestVoteTally_BetPass_Regex(t *testing.T) {
	r5 := map[string]string{
		"gpt":  "**Vote:** BET\nCONFIDENCE: 80",
		"opus": "VOTE: PASS\nConfidence 65/100",
	}
	yes, no, details := VoteTally(r5)
	assert.Equal(t, float64(80), yes)
	assert.Equal(t, float64(65), no)
	assert.Len(t, details, 2)
}

func TestVoteTally_Deploy_Regex(t *testing.T) {
	r5 := map[string]string{
		"gpt":  "**Verdict:** DEPLOY\nConfidence: 75/100\nSome analysis here",
		"opus": "Verdict: PASS\nConfidence: 55/100",
	}
	yes, no, _ := VoteTally(r5)
	assert.Equal(t, float64(75), yes)
	assert.Equal(t, float64(55), no)
}

func TestVoteTally_Adversarial(t *testing.T) {
	t.Run("confidence over 100", func(t *testing.T) {
		r5 := map[string]string{
			"gpt": `{"vote":"YES","confidence":150,"reasoning":"","top_concern":"","roi_range":"","message_to_operator":""}`,
		}
		yes, _, details := VoteTally(r5)
		assert.Equal(t, float64(100), yes, "confidence is clamped to 100")
		require.Len(t, details, 1)
		assert.Equal(t, "- **GPT**: YES @ 100/100 (weight: 100)", details[0])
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
	t.Run("both YES and NO in same response", func(t *testing.T) {
		r5 := map[string]string{"gpt": "VOTE: YES and then VOTE: NO"}
		yes, no, details := VoteTally(r5)
		assert.Len(t, details, 1)
		assert.True(t, yes != 0 || no != 0)
	})
}

// --- Slugify and GenerateID tests ---

func TestSlugify(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Should we adopt Rust?", "should-we-adopt-rust"},
		{"Hello, World!!!", "hello-world"},
		{"  spaces  everywhere  ", "spaces-everywhere"},
		{"", "session"},
		{"a", "a"},
		{strings.Repeat("x", 100), strings.Repeat("x", 60)},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := Slugify(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGenerateID(t *testing.T) {
	id := GenerateID("Should we adopt Rust?")
	// Format: {8 chars}-{slug}
	parts := strings.SplitN(id, "-", 2)
	require.Len(t, parts, 2)
	assert.Len(t, parts[0], 8, "random prefix should be 8 chars")
	assert.Contains(t, parts[1], "should-we-adopt-rust")

	// IDs should be unique.
	id2 := GenerateID("Should we adopt Rust?")
	assert.NotEqual(t, id, id2, "IDs should be unique")
}

// --- Writer tests (new session.json format) ---

func TestWriter_EnsureDir(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)

	root, err := w.EnsureDir("Test Topic")
	require.NoError(t, err)
	assert.NotEmpty(t, root)
	assert.Contains(t, root, "test-topic")

	// Verify session.json was created.
	b, err := os.ReadFile(filepath.Join(root, "session.json"))
	require.NoError(t, err)
	var sd SessionData
	require.NoError(t, json.Unmarshal(b, &sd))
	assert.Equal(t, "Test Topic", sd.Topic)
	assert.Equal(t, "in_progress", sd.Status)
	assert.NotEmpty(t, sd.ID)

	// Second call returns same dir.
	root2, err := w.EnsureDir("Different Topic")
	require.NoError(t, err)
	assert.Equal(t, root, root2)
}

func TestWriter_WriteTopic(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	_, err := w.EnsureDir("initial")
	require.NoError(t, err)

	require.NoError(t, w.WriteTopic("updated topic"))
	sd := loadSessionJSON(t, w.Dir())
	assert.Equal(t, "updated topic", sd.Topic)
}

func TestWriter_WriteRoundModel(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	_, err := w.EnsureDir("test")
	require.NoError(t, err)

	require.NoError(t, w.WriteRoundModel(0, "gpt", "response A", "thinking..."))
	require.NoError(t, w.WriteRoundModel(0, "opus", "response B", ""))

	sd := loadSessionJSON(t, w.Dir())
	require.NotNil(t, sd.Rounds["0"])
	assert.Equal(t, "response A", sd.Rounds["0"].Results["gpt"])
	assert.Equal(t, "response B", sd.Rounds["0"].Results["opus"])
	assert.Equal(t, "thinking...", sd.Rounds["0"].Reasoning["gpt"])
}

func TestWriter_WriteRoundSummary(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	_, err := w.EnsureDir("test")
	require.NoError(t, err)

	require.NoError(t, w.WriteRoundSummary(2, "Summary text here"))
	sd := loadSessionJSON(t, w.Dir())
	assert.Equal(t, "Summary text here", sd.Rounds["2"].Summary)
}

func TestWriter_WriteAnonymization(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	_, err := w.EnsureDir("test")
	require.NoError(t, err)

	master := map[string]string{"gpt": "Alpha"}
	reverse := map[string]string{"Alpha": "gpt"}
	require.NoError(t, w.WriteAnonymization(master, reverse, "mapping text"))

	sd := loadSessionJSON(t, w.Dir())
	require.NotNil(t, sd.Anonymization)
	assert.Equal(t, "Alpha", sd.Anonymization.MasterMap["gpt"])
	assert.Equal(t, "gpt", sd.Anonymization.ReverseMap["Alpha"])
}

func TestWriter_WriteVerdict(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	_, err := w.EnsureDir("test")
	require.NoError(t, err)

	r4 := map[string]string{"gpt": "synthesis"}
	r5 := map[string]string{"gpt": "vote"}
	details := []string{"- **GPT**: YES @ 80/100"}
	require.NoError(t, w.WriteVerdict("Topic", "mapping", r4, r5, 0.5, details, "WAR ROOM VERDICT", "Synthesized", "Votes"))

	sd := loadSessionJSON(t, w.Dir())
	assert.Contains(t, sd.Verdict, "WAR ROOM VERDICT")
	assert.Equal(t, "complete", sd.Status)
}

// --- LoadState tests (new format) ---

func TestLoadState_NewFormat(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	root, err := w.EnsureDir("test topic")
	require.NoError(t, err)

	// Write some round data.
	for _, model := range []string{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"} {
		require.NoError(t, w.WriteRoundModel(0, model, "r0-"+model, ""))
	}
	require.NoError(t, w.WriteRoundSummary(0, "round 0 summary"))

	topic, master, reverse, history, summaries, resumeRound, err := LoadState(root, sim.OSFS{})
	require.NoError(t, err)
	assert.Equal(t, "test topic", topic)
	assert.NotNil(t, master)
	assert.NotNil(t, reverse)
	assert.Len(t, history[0], 6)
	assert.Equal(t, "round 0 summary", summaries[0])
	assert.Equal(t, 1, resumeRound, "should resume from round 1")
}

func TestLoadState_NonUniformRounds(t *testing.T) {
	// Strategy preset: round 4 has only 2 models (gpt, opus).
	// Verify resume detection respects per-round model counts.
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	root, err := w.EnsureDir("non-uniform test")
	require.NoError(t, err)
	require.NoError(t, w.WritePreset("strategy"))

	speakingOrder := [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
		{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
	}

	// Complete rounds 0-4 (including the 2-model round 4).
	for r := 0; r <= 4; r++ {
		for _, model := range speakingOrder[r] {
			require.NoError(t, w.WriteRoundModel(r, model, fmt.Sprintf("r%d-%s", r, model), ""))
		}
	}

	_, _, _, _, _, resumeRound, err := LoadState(root, sim.OSFS{})
	require.NoError(t, err)
	assert.Equal(t, 5, resumeRound, "should resume from round 5 after completing 0-4")
}

func TestLoadState_LegacyFormat(t *testing.T) {
	dir := t.TempDir()
	// Write legacy files directly.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("legacy topic"), 0644))
	round0Results := map[string]string{
		"gemini": "r0", "deepseek": "r0", "kimi": "r0", "gpt": "r0", "opus": "r0", "grok": "r0",
	}
	payload0 := map[string]interface{}{"round": 0, "results": round0Results}
	jb, _ := json.MarshalIndent(payload0, "", "  ")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "round_0.json"), jb, 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "round_1_kimi.txt"), []byte("r1"), 0644))

	topic, _, _, history, _, resumeRound, err := LoadState(dir, sim.OSFS{})
	require.NoError(t, err)
	assert.Equal(t, "legacy topic", topic)
	assert.Equal(t, 1, resumeRound)
	assert.Len(t, history[0], 6)
	assert.Equal(t, "r1", history[1]["kimi"])
}

func TestLoadState_TopicAndAnonymization(t *testing.T) {
	dir := t.TempDir()
	// Create a session.json with anonymization.
	sd := SessionData{
		ID:     "test-id",
		Topic:  "my debate",
		Status: "in_progress",
		Anonymization: &AnonymizationData{
			MasterMap:  map[string]string{"gpt": "Alpha"},
			ReverseMap: map[string]string{"Alpha": "gpt"},
		},
		Rounds:    make(map[string]*RoundData),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	b, _ := json.Marshal(sd)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "session.json"), b, 0644))

	topic, master, reverse, _, _, resumeRound, err := LoadState(dir, sim.OSFS{})
	require.NoError(t, err)
	assert.Equal(t, "my debate", topic)
	assert.Equal(t, "Alpha", master["gpt"])
	assert.Equal(t, "gpt", reverse["Alpha"])
	assert.Equal(t, 0, resumeRound)
}

func TestLoadState_Adversarial(t *testing.T) {
	t.Run("missing directory", func(t *testing.T) {
		_, _, _, _, _, _, err := LoadState("/nonexistent/path/12345", sim.OSFS{})
		require.NoError(t, err)
	})
	t.Run("corrupt session.json falls back to legacy", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "session.json"), []byte("not json"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("fallback topic"), 0644))
		topic, _, _, _, _, _, err := LoadState(dir, sim.OSFS{})
		require.NoError(t, err)
		assert.Equal(t, "fallback topic", topic)
	})
}

func TestReadPreset(t *testing.T) {
	t.Run("from session.json", func(t *testing.T) {
		dir := t.TempDir()
		sd := SessionData{ID: "test", Preset: "polymarket", Status: "in_progress", Rounds: make(map[string]*RoundData)}
		b, _ := json.Marshal(sd)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "session.json"), b, 0644))
		assert.Equal(t, "polymarket", ReadPreset(dir, sim.OSFS{}))
	})
	t.Run("legacy preset.txt", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "preset.txt"), []byte("polymarket"), 0644))
		assert.Equal(t, "polymarket", ReadPreset(dir, sim.OSFS{}))
	})
	t.Run("default", func(t *testing.T) {
		dir := t.TempDir()
		assert.Equal(t, "strategy", ReadPreset(dir, sim.OSFS{}))
	})
}

func TestDefaultLoader_Load(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	root, err := w.EnsureDir("resume topic")
	require.NoError(t, err)

	name := filepath.Base(root)
	loader := DefaultLoader{
		FS: sim.OSFS{},
		Getenv: func(key string) string {
			if key == "WARROOM_DIR" {
				return dir
			}
			return ""
		},
		Getwd: os.Getwd,
	}
	sessionDir, topic, master, reverse, history, summaries, resumeRound, loadErr := loader.Load(name)
	require.NoError(t, loadErr)
	assert.Equal(t, root, sessionDir)
	assert.Equal(t, "resume topic", topic)
	assert.NotNil(t, master)
	assert.NotNil(t, reverse)
	assert.NotNil(t, history)
	assert.NotNil(t, summaries)
	assert.Equal(t, 0, resumeRound)
}

func TestLoadSessionData(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	root, err := w.EnsureDir("test")
	require.NoError(t, err)

	sd := LoadSessionData(root, sim.OSFS{})
	require.NotNil(t, sd)
	assert.Equal(t, "test", sd.Topic)
	assert.Equal(t, "in_progress", sd.Status)
}

func TestWriter_SetDir_LoadsExisting(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	root, err := w.EnsureDir("original topic")
	require.NoError(t, err)

	// Create a new writer and set dir to the existing session.
	w2 := NewWriter(sim.OSFS{}, sim.WallClock{}, dir)
	w2.SetDir(root)
	assert.Equal(t, "original topic", w2.Data().Topic)
}

// loadSessionJSON is a test helper to load and parse session.json from a dir.
func loadSessionJSON(t *testing.T, dir string) SessionData {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "session.json"))
	require.NoError(t, err)
	var sd SessionData
	require.NoError(t, json.Unmarshal(b, &sd))
	return sd
}
