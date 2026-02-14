package cassette_test

import (
	"encoding/json"
	"testing"

	openai "github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/iota-uz/warroom/internal/cassette"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/sim"
)

// --- Format tests ---

func TestParse_ValidCassette(t *testing.T) {
	data := joinLines(
		mustJSON(cassette.Header{Type: "header", Version: 1, Topic: "test topic", Timestamp: "2026-02-09T12:00:00Z"}),
		mustJSON(cassette.Entry{Type: "call", ModelKey: "opus", Content: "OK", Prompt: 5, Complete: 1}),
		mustJSON(cassette.Entry{Type: "call_discovery", Content: "What is your goal?", Prompt: 100, Complete: 50}),
		mustJSON(cassette.Entry{Type: "call_with_tools", ModelKey: "gpt", Content: "Analysis...", Prompt: 1000, Complete: 500}),
		mustJSON(cassette.Trailer{Type: "trailer", FinalTopic: "final topic"}),
	)

	c, err := cassette.Parse(data)
	require.NoError(t, err)

	assert.Equal(t, 1, c.Header.Version)
	assert.Equal(t, "test topic", c.Header.Topic)
	assert.Len(t, c.Entries, 3)
	assert.Equal(t, "call", c.Entries[0].Type)
	assert.Equal(t, "call_discovery", c.Entries[1].Type)
	assert.Equal(t, "call_with_tools", c.Entries[2].Type)
	assert.NotNil(t, c.Trailer)
	assert.Equal(t, "final topic", c.FinalTopic())
}

func TestParse_MissingTrailer_FallsBackToHeaderTopic(t *testing.T) {
	data := joinLines(
		mustJSON(cassette.Header{Type: "header", Version: 1, Topic: "header topic", Timestamp: "2026-02-09T12:00:00Z"}),
		mustJSON(cassette.Entry{Type: "call", ModelKey: "opus", Content: "OK", Prompt: 5, Complete: 1}),
	)

	c, err := cassette.Parse(data)
	require.NoError(t, err)
	assert.Nil(t, c.Trailer)
	assert.Equal(t, "header topic", c.FinalTopic())
}

func TestParse_MissingHeader_ReturnsError(t *testing.T) {
	data := joinLines(
		mustJSON(cassette.Entry{Type: "call", ModelKey: "opus", Content: "OK"}),
	)

	_, err := cassette.Parse(data)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "missing header")
}

func TestParse_UnsupportedVersion_ReturnsError(t *testing.T) {
	data := joinLines(
		mustJSON(cassette.Header{Type: "header", Version: 999, Topic: "x", Timestamp: "2026-02-09T12:00:00Z"}),
	)

	_, err := cassette.Parse(data)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported version")
}

func TestParse_EmptyLines_Ignored(t *testing.T) {
	data := joinLines(
		mustJSON(cassette.Header{Type: "header", Version: 1, Topic: "t", Timestamp: "2026-02-09T12:00:00Z"}),
		[]byte(""),
		mustJSON(cassette.Entry{Type: "call", ModelKey: "opus", Content: "OK"}),
		[]byte(""),
	)

	c, err := cassette.Parse(data)
	require.NoError(t, err)
	assert.Len(t, c.Entries, 1)
}

func TestEntry_DiscoveryWithToolCalls_RoundTrips(t *testing.T) {
	entry := cassette.Entry{
		Type: "call_discovery",
		ToolCalls: []openai.ToolCall{
			{
				ID:   "tc_1",
				Type: openai.ToolTypeFunction,
				Function: openai.FunctionCall{
					Name:      "ask_user",
					Arguments: `{"questions":[{"question":"What?","header":"Q1","options":[{"label":"A","description":"a"}],"multiSelect":false}]}`,
				},
			},
		},
		Prompt:   100,
		Complete: 50,
	}

	data, err := json.Marshal(entry)
	require.NoError(t, err)

	var parsed cassette.Entry
	require.NoError(t, json.Unmarshal(data, &parsed))
	assert.Len(t, parsed.ToolCalls, 1)
	assert.Equal(t, "ask_user", parsed.ToolCalls[0].Function.Name)
}

// --- RecordingAPI tests ---

func TestRecordingAPI_RecordsCallEntries(t *testing.T) {
	fs := sim.NewMemFS()
	_ = fs.MkdirAll("/tmp", 0755)
	path := "/tmp/test.cassette"

	inner := &mockAPI{
		callResult: mockCallResult{content: "hello", prompt: 10, complete: 5},
	}
	clock := sim.NewFixedClock()

	rec, err := cassette.NewRecordingAPI(inner, fs, path, "my topic", false, clock)
	require.NoError(t, err)

	// Make a Call.
	content, pt, ct, err := rec.Call("opus", nil, 100)
	require.NoError(t, err)
	assert.Equal(t, "hello", content)
	assert.Equal(t, 10, pt)
	assert.Equal(t, 5, ct)

	// Write trailer.
	require.NoError(t, rec.WriteTrailer("final topic"))

	// Parse the cassette.
	c, err := cassette.Load(fs, path)
	require.NoError(t, err)

	assert.Equal(t, "my topic", c.Header.Topic)
	assert.Len(t, c.Entries, 1)
	assert.Equal(t, "call", c.Entries[0].Type)
	assert.Equal(t, "opus", c.Entries[0].ModelKey)
	assert.Equal(t, "hello", c.Entries[0].Content)
	assert.Equal(t, "final topic", c.FinalTopic())
}

func TestRecordingAPI_RecordsDiscoveryEntries(t *testing.T) {
	fs := sim.NewMemFS()
	_ = fs.MkdirAll("/tmp", 0755)
	path := "/tmp/test.cassette"

	toolCalls := []openai.ToolCall{
		{ID: "tc_1", Type: openai.ToolTypeFunction, Function: openai.FunctionCall{Name: "update_topic", Arguments: `{}`}},
	}
	inner := &mockAPI{
		discoveryResult: mockDiscoveryResult{content: "", toolCalls: toolCalls, prompt: 50, complete: 25},
	}
	clock := sim.NewFixedClock()

	rec, err := cassette.NewRecordingAPI(inner, fs, path, "topic", false, clock)
	require.NoError(t, err)

	content, tcs, pt, ct, err := rec.CallDiscoveryStep(nil, nil, 100)
	require.NoError(t, err)
	assert.Empty(t, content)
	assert.Len(t, tcs, 1)
	assert.Equal(t, 50, pt)
	assert.Equal(t, 25, ct)

	c, err := cassette.Load(fs, path)
	require.NoError(t, err)
	assert.Len(t, c.Entries, 1)
	assert.Equal(t, "call_discovery", c.Entries[0].Type)
	assert.Len(t, c.Entries[0].ToolCalls, 1)
}

func TestRecordingAPI_RecordsCallWithToolsEntries(t *testing.T) {
	fs := sim.NewMemFS()
	_ = fs.MkdirAll("/tmp", 0755)
	path := "/tmp/test.cassette"

	inner := &mockAPI{
		toolResult: mockToolResult{content: "analysis result", reasoning: "thinking..."},
	}
	clock := sim.NewFixedClock()

	rec, err := cassette.NewRecordingAPI(inner, fs, path, "topic", false, clock)
	require.NoError(t, err)

	content, reasoning, err := rec.CallWithTools("gpt", nil, 100, 0, nil, true, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "analysis result", content)
	assert.Equal(t, "thinking...", reasoning)

	c, err := cassette.Load(fs, path)
	require.NoError(t, err)
	assert.Len(t, c.Entries, 1)
	assert.Equal(t, "call_with_tools", c.Entries[0].Type)
	assert.Equal(t, "gpt", c.Entries[0].ModelKey)
	assert.Equal(t, "analysis result", c.Entries[0].Content)
	assert.Equal(t, "thinking...", c.Entries[0].Reasoning)
}

// --- PlaybackAPI tests ---

func TestPlaybackAPI_PopsFromCorrectQueues(t *testing.T) {
	c := &cassette.Cassette{
		Header: cassette.Header{Type: "header", Version: 1, Topic: "test"},
		Entries: []cassette.Entry{
			{Type: "call", ModelKey: "opus", Content: "OK", Prompt: 5, Complete: 1},
			{Type: "call", ModelKey: "summarizer", Content: "Summary", Prompt: 200, Complete: 100},
			{Type: "call_with_tools", ModelKey: "gpt", Content: "Analysis", Prompt: 1000, Complete: 500},
			{Type: "call_discovery", Content: "What's your goal?", Prompt: 50, Complete: 25},
		},
		Trailer: &cassette.Trailer{Type: "trailer", FinalTopic: "final"},
	}

	p := cassette.NewPlaybackFromCassette(c)

	// Call pops from correct model key.
	content, pt, ct, err := p.Call("opus", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "OK", content)
	assert.Equal(t, 5, pt)
	assert.Equal(t, 1, ct)

	content, _, _, err = p.Call("summarizer", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "Summary", content)

	// CallWithTools pops from tool queue.
	toolContent, _, err := p.CallWithTools("gpt", nil, 0, 0, nil, false, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "Analysis", toolContent)

	// CallDiscoveryStep pops from discovery queue.
	discContent, _, _, _, err := p.CallDiscoveryStep(nil, nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "What's your goal?", discContent)

	// Metadata.
	assert.Equal(t, "final", p.FinalTopic())
	assert.True(t, p.HasDiscovery())
}

func TestPlaybackAPI_ErrorWhenQueueExhausted(t *testing.T) {
	c := &cassette.Cassette{
		Header: cassette.Header{Type: "header", Version: 1, Topic: "test"},
	}
	p := cassette.NewPlaybackFromCassette(c)

	_, _, _, err := p.Call("opus", nil, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no more Call entries")

	_, _, err = p.CallWithTools("gpt", nil, 0, 0, nil, false, nil, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no more CallWithTools entries")

	_, _, _, _, err = p.CallDiscoveryStep(nil, nil, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no more CallDiscoveryStep entries")
}

func TestPlaybackAPI_RecordedErrorsAreReplayed(t *testing.T) {
	c := &cassette.Cassette{
		Header: cassette.Header{Type: "header", Version: 1, Topic: "test"},
		Entries: []cassette.Entry{
			{Type: "call", ModelKey: "opus", Error: "api timeout"},
		},
	}
	p := cassette.NewPlaybackFromCassette(c)

	_, _, _, err := p.Call("opus", nil, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "api timeout")
}

func TestPlaybackAPI_CallWithTools_CallsRecordUsage(t *testing.T) {
	c := &cassette.Cassette{
		Header: cassette.Header{Type: "header", Version: 1, Topic: "test"},
		Entries: []cassette.Entry{
			{Type: "call_with_tools", ModelKey: "gpt", Content: "x", Prompt: 100, Complete: 50},
		},
	}
	p := cassette.NewPlaybackFromCassette(c)

	var recordedRound, recordedPrompt, recordedComplete int
	var recordedModel string
	usage := func(rn int, mk string, pt, ct int) {
		recordedRound = rn
		recordedModel = mk
		recordedPrompt = pt
		recordedComplete = ct
	}

	_, _, err := p.CallWithTools("gpt", nil, 0, 2, nil, false, nil, usage)
	require.NoError(t, err)
	assert.Equal(t, 2, recordedRound)
	assert.Equal(t, "gpt", recordedModel)
	assert.Equal(t, 100, recordedPrompt)
	assert.Equal(t, 50, recordedComplete)
}

func TestPlaybackAPI_HasDiscovery_False(t *testing.T) {
	c := &cassette.Cassette{
		Header: cassette.Header{Type: "header", Version: 1, Topic: "test"},
		Entries: []cassette.Entry{
			{Type: "call", ModelKey: "opus", Content: "OK"},
		},
	}
	p := cassette.NewPlaybackFromCassette(c)
	assert.False(t, p.HasDiscovery())
}

// --- Round-trip test: Record then Playback ---

func TestRoundTrip_RecordThenPlayback(t *testing.T) {
	fs := sim.NewMemFS()
	_ = fs.MkdirAll("/tmp", 0755)
	path := "/tmp/roundtrip.cassette"

	// Build a mock API with varied responses.
	inner := &sequentialMockAPI{
		calls: []mockCallResult{
			{content: "Smoke OK", prompt: 5, complete: 1},
			{content: "Summary R0", prompt: 200, complete: 100},
			{content: "Automod R0", prompt: 50, complete: 25},
		},
		toolCalls: []mockToolResult{
			{content: "DeepSeek analysis", reasoning: ""},
			{content: "GPT analysis", reasoning: "thinking"},
		},
		discoveries: []mockDiscoveryResult{
			{content: "Topic set", prompt: 100, complete: 50},
		},
	}
	clock := sim.NewFixedClock()

	// Record.
	rec, err := cassette.NewRecordingAPI(inner, fs, path, "initial topic", true, clock)
	require.NoError(t, err)

	// Simulate API calls in order.
	_, _, _, _, err = rec.CallDiscoveryStep(nil, nil, 100)
	require.NoError(t, err)

	_, _, _, err = rec.Call("opus", nil, 10) // smoke
	require.NoError(t, err)

	_, _, err = rec.CallWithTools("deepseek", nil, 1000, 0, nil, true, nil, nil)
	require.NoError(t, err)

	_, _, err = rec.CallWithTools("gpt", nil, 1000, 0, nil, true, nil, nil)
	require.NoError(t, err)

	_, _, _, err = rec.Call("summarizer", nil, 5000) // summary
	require.NoError(t, err)

	_, _, _, err = rec.Call("moderator", nil, 500) // automod
	require.NoError(t, err)

	require.NoError(t, rec.WriteTrailer("final topic"))

	// Load and verify.
	playback, err := cassette.LoadPlayback(fs, path)
	require.NoError(t, err)

	assert.Equal(t, "initial topic", playback.Header().Topic)
	assert.Equal(t, "final topic", playback.FinalTopic())
	assert.True(t, playback.Header().CheapMode)
	assert.True(t, playback.HasDiscovery())

	// Replay in same order.
	content, _, _, _, err := playback.CallDiscoveryStep(nil, nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "Topic set", content)

	content, _, _, err = playback.Call("opus", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "Smoke OK", content)

	content, _, err = playback.CallWithTools("deepseek", nil, 0, 0, nil, false, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "DeepSeek analysis", content)

	content, _, err = playback.CallWithTools("gpt", nil, 0, 0, nil, false, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "GPT analysis", content)

	content, _, _, err = playback.Call("summarizer", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "Summary R0", content)

	content, _, _, err = playback.Call("moderator", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "Automod R0", content)
}

// --- Helpers ---

func mustJSON(v interface{}) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func joinLines(lines ...[]byte) []byte {
	var out []byte
	for _, l := range lines {
		if len(l) > 0 {
			out = append(out, l...)
		}
		out = append(out, '\n')
	}
	return out
}

// mockAPI is a simple mock for testing the RecordingAPI wrapper.
type mockAPI struct {
	callResult      mockCallResult
	discoveryResult mockDiscoveryResult
	toolResult      mockToolResult
}

type mockCallResult struct {
	content  string
	prompt   int
	complete int
	err      error
}

type mockDiscoveryResult struct {
	content   string
	toolCalls []openai.ToolCall
	prompt    int
	complete  int
	err       error
}

type mockToolResult struct {
	content   string
	reasoning string
	err       error
}

func (m *mockAPI) Call(_ string, _ []openrouter.Message, _ int) (string, int, int, error) {
	return m.callResult.content, m.callResult.prompt, m.callResult.complete, m.callResult.err
}

func (m *mockAPI) CallDiscoveryStep(_ []openrouter.DiscoveryMessage, _ []openai.Tool, _ int) (string, []openai.ToolCall, int, int, error) {
	return m.discoveryResult.content, m.discoveryResult.toolCalls, m.discoveryResult.prompt, m.discoveryResult.complete, m.discoveryResult.err
}

func (m *mockAPI) CallWithResponseFormat(_ string, _ []openrouter.Message, _ int, _ interface{}) (string, int, int, error) {
	return m.callResult.content, m.callResult.prompt, m.callResult.complete, m.callResult.err
}

func (m *mockAPI) CallWithTools(_ string, _ []openrouter.Message, _ int, _ int, _ openrouter.ToolExecutor, _ bool, _ *openrouter.CostTracker, _ func(int, string, int, int)) (string, string, error) {
	return m.toolResult.content, m.toolResult.reasoning, m.toolResult.err
}

// sequentialMockAPI serves responses in order from separate queues.
type sequentialMockAPI struct {
	calls       []mockCallResult
	toolCalls   []mockToolResult
	discoveries []mockDiscoveryResult
	callIdx     int
	toolIdx     int
	discIdx     int
}

func (s *sequentialMockAPI) Call(_ string, _ []openrouter.Message, _ int) (string, int, int, error) {
	if s.callIdx >= len(s.calls) {
		return "", 0, 0, nil
	}
	r := s.calls[s.callIdx]
	s.callIdx++
	return r.content, r.prompt, r.complete, r.err
}

func (s *sequentialMockAPI) CallDiscoveryStep(_ []openrouter.DiscoveryMessage, _ []openai.Tool, _ int) (string, []openai.ToolCall, int, int, error) {
	if s.discIdx >= len(s.discoveries) {
		return "", nil, 0, 0, nil
	}
	r := s.discoveries[s.discIdx]
	s.discIdx++
	return r.content, r.toolCalls, r.prompt, r.complete, r.err
}

func (s *sequentialMockAPI) CallWithResponseFormat(_ string, _ []openrouter.Message, _ int, _ interface{}) (string, int, int, error) {
	return s.Call("", nil, 0)
}

func (s *sequentialMockAPI) CallWithTools(_ string, _ []openrouter.Message, _ int, _ int, _ openrouter.ToolExecutor, _ bool, _ *openrouter.CostTracker, _ func(int, string, int, int)) (string, string, error) {
	if s.toolIdx >= len(s.toolCalls) {
		return "", "", nil
	}
	r := s.toolCalls[s.toolIdx]
	s.toolIdx++
	return r.content, r.reasoning, r.err
}
