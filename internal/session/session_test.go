package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iota-uz/warroom/internal/sim"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testDir(path string) Dir {
	return Dir{Root: path, FS: sim.OSFS{}, Clock: sim.WallClock{}}
}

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
	d := testDir(dir)
	require.NoError(t, d.WriteTopic("test topic"))
	round0Results := map[string]string{
		"gemini": "r0", "deepseek": "r0", "kimi": "r0", "gpt": "r0", "opus": "r0", "grok": "r0",
	}
	payload0 := map[string]interface{}{"round": 0, "results": round0Results}
	jb, _ := json.MarshalIndent(payload0, "", "  ")
	require.NoError(t, os.WriteFile(d.Path("round_0.json"), jb, 0644))
	require.NoError(t, os.WriteFile(d.Path("round_1_kimi.txt"), []byte("r1"), 0644))

	topic, master, reverse, history, summaries, resumeRound, err := LoadState(dir, sim.OSFS{})
	require.NoError(t, err)
	assert.Equal(t, "test topic", topic)
	assert.Equal(t, 1, resumeRound)
	assert.Len(t, history[0], 6)
	assert.Equal(t, "r1", history[1]["kimi"])
	_ = master
	_ = reverse
	_ = summaries
}

// BET/PASS tests for polymarket preset vote format.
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

// Adversarial tests: VoteTally and LoadState edge cases.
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

func TestLoadState_TopicAndAnonymization(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	require.NoError(t, d.WriteTopic("my debate"))
	anonPayload := map[string]interface{}{
		"master_map":  map[string]string{"gpt": "Alpha"},
		"reverse_map": map[string]string{"Alpha": "gpt"},
	}
	jb, _ := json.Marshal(anonPayload)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "anonymization_map.json"), jb, 0644))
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
	t.Run("corrupt round JSON", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("topic"), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "round_0.json"), []byte("not json"), 0644))
		topic, _, _, history, _, resumeRound, err := LoadState(dir, sim.OSFS{})
		require.NoError(t, err)
		assert.Equal(t, "topic", topic)
		assert.Len(t, history[0], 0)
		assert.Equal(t, 0, resumeRound)
	})
}

func TestDir_WriteTopic(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	require.NoError(t, d.WriteTopic("my topic"))
	b, err := os.ReadFile(d.Path("topic.txt"))
	require.NoError(t, err)
	assert.Equal(t, "my topic", string(b))
}

func TestDir_WriteRound(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	results := map[string]string{"gpt": "response A", "opus": "response B"}
	require.NoError(t, d.WriteRound(1, "PITCH", "the topic", results, defaultSpeakingOrder()))
	md, err := os.ReadFile(d.Path("round_1.md"))
	require.NoError(t, err)
	body := string(md)
	assert.Contains(t, body, "# Round 1 — PITCH")
	assert.Contains(t, body, "GPT")
	assert.Contains(t, body, "response A")
	assert.Contains(t, body, "OPUS")
	assert.Contains(t, body, "response B")
	var j struct {
		Round   int               `json:"round"`
		Results map[string]string `json:"results"`
	}
	jb, _ := os.ReadFile(d.Path("round_1.json"))
	require.NoError(t, json.Unmarshal(jb, &j))
	assert.Equal(t, 1, j.Round)
	assert.Equal(t, results, j.Results)
}

func TestDir_WriteRoundSummary(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	require.NoError(t, d.WriteRoundSummary(2, "Summary text here"))
	b, err := os.ReadFile(d.Path("round_2_summary.md"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "# Round 2 — Summary")
	assert.Contains(t, string(b), "Summary text here")
}

func TestDir_WriteAnonymization(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	master := map[string]string{"gpt": "Alpha"}
	reverse := map[string]string{"Alpha": "gpt"}
	require.NoError(t, d.WriteAnonymization(master, reverse, "# Mapping\nAlpha = GPT"))
	assert.FileExists(t, d.Path("anonymization_map.md"))
	assert.FileExists(t, d.Path("anonymization_map.json"))
	b, _ := os.ReadFile(d.Path("anonymization_map.json"))
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(b, &m))
	assert.Equal(t, "Alpha", m["master_map"].(map[string]interface{})["gpt"])
}

func TestDir_WriteVerdict(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	r4 := map[string]string{"gpt": "synthesis"}
	r5 := map[string]string{"gpt": "vote"}
	details := []string{"- **GPT**: YES @ 80/100"}
	require.NoError(t, d.WriteVerdict("Topic", "mapping", r4, r5, 0.5, details, "WAR ROOM v6 — FINAL VERDICT", "Synthesized Strategy", "Final Votes — Confidence Weighted"))
	b, err := os.ReadFile(d.Path("VERDICT.md"))
	require.NoError(t, err)
	body := string(b)
	assert.Contains(t, body, "WAR ROOM v6")
	assert.Contains(t, body, "Topic")
	assert.Contains(t, body, "Synthesized Strategy")
	assert.Contains(t, body, "synthesis")
	assert.Contains(t, body, "Weighted Tally")
	assert.Contains(t, body, "$0.5000")
}

func TestDefaultLoader_Load(t *testing.T) {
	dir := t.TempDir()
	d := testDir(dir)
	require.NoError(t, d.WriteTopic("resume topic"))
	// Load by explicit dir name (base is cwd/sessions; we can't use that easily from test).
	// So test with a loader that resolves to our temp dir: use filepath.Base(dir) and set WARROOM_DIR to parent.
	base := filepath.Dir(dir)
	name := filepath.Base(dir)
	loader := DefaultLoader{
		FS:     sim.OSFS{},
		Getenv: func(key string) string {
			if key == "WARROOM_DIR" {
				return base
			}
			return ""
		},
		Getwd: os.Getwd,
	}
	sessionDir, topic, master, reverse, history, summaries, resumeRound, err := loader.Load(name)
	require.NoError(t, err)
	assert.Equal(t, dir, sessionDir)
	assert.Equal(t, "resume topic", topic)
	assert.NotNil(t, master)
	assert.NotNil(t, reverse)
	assert.NotNil(t, history)
	assert.NotNil(t, summaries)
	assert.Equal(t, 0, resumeRound)
}
