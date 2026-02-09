package tui

import (
	"testing"

	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewModel_HasLiveAPIAndSessionLoader(t *testing.T) {
	m := NewModel(ModelOpts{})
	assert.NotNil(t, m.API)
	assert.NotNil(t, m.SessionLoader)
}

func TestModel_Update_InitMsg_TransitionsToTopicInput(t *testing.T) {
	m := NewModel(ModelOpts{})
	// Use mock API so no real network calls if Update ever triggers an API Cmd in this path.
	m.API = &openrouter.MockOpenRouterAPI{}
	// Provide an API key so init goes to topic_input (CI has no OPENROUTER_API_KEY).
	m.Env = envWithAPIKey(m.Env, "test-key")
	updated, cmd := m.Update(initMsg{})
	require.NotNil(t, cmd)
	out := updated.(Model)
	assert.Equal(t, phaseTopicInput, out.Phase)
	assert.Contains(t, out.StatusLine, "mission or topic")
}

func TestModel_Update_InitMsg_WithResumeSession_ReturnsLoadResumeCmd(t *testing.T) {
	loaded := false
	loader := &mockSessionLoader{
		loadFn: func(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) {
			loaded = true
			return "/tmp/sess", "resumed topic", nil, nil, make(map[int]map[string]string), make(map[int]string), 0, nil
		},
	}
	m := NewModel(ModelOpts{ResumeSession: "latest"})
	m.API = &openrouter.MockOpenRouterAPI{}
	m.SessionLoader = loader
	// Provide an API key so init goes to resume_loading (CI has no OPENROUTER_API_KEY).
	m.Env = envWithAPIKey(m.Env, "test-key")
	updated, cmd := m.Update(initMsg{})
	require.NotNil(t, cmd)
	out := updated.(Model)
	assert.Equal(t, phaseResumeLoading, out.Phase)
	// Run the Cmd to simulate async load
	msg := cmd()
	sl, ok := msg.(SessionLoadedMsg)
	require.True(t, ok)
	require.NoError(t, sl.Err)
	assert.True(t, loaded)
	assert.Equal(t, "resumed topic", sl.Topic)
}

func TestModel_runCurrentModelCmd_UsesSystemPromptFuncWhenSet(t *testing.T) {
	m := NewModel(ModelOpts{})
	m.API = &openrouter.MockOpenRouterAPI{}
	m.Phase = phaseRound
	m.CurrentRound = 0
	m.CurrentModelIx = 0
	m.LiveTicks = false // disable spinner ticks so Cmd returns directly (not batched)
	m.RoundResults = make(map[int]map[string]string)
	m.SystemPromptFunc = func(modelKey string, round int) string {
		return "injected system prompt"
	}
	m.RoundPromptFunc = func(modelKey string, round int) string {
		return "injected user prompt"
	}
	ptr := &m
	cmd := ptr.runCurrentModelCmd()
	require.NotNil(t, cmd)
	// Run Cmd; mock API returns empty content and no error
	msg := cmd()
	result, ok := msg.(APICallResult)
	require.True(t, ok)
	assert.NoError(t, result.Err)
	// Prompts were used by the API mock; we only verify the Cmd ran without panic
}

type mockSessionLoader struct {
	loadFn func(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error)
}

func (m *mockSessionLoader) Load(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) {
	return m.loadFn(sessionID)
}

// Ensure mockSessionLoader implements session.SessionLoader.
var _ session.SessionLoader = (*mockSessionLoader)(nil)

// envWithAPIKey returns a copy of env with Getenv stubbed to return apiKey for OPENROUTER_API_KEY,
// so init doesn't go to api_key_setup in CI where the key is unset.
func envWithAPIKey(env *sim.Env, apiKey string) *sim.Env {
	if env == nil {
		return nil
	}
	getenv := func(k string) string {
		if k == "OPENROUTER_API_KEY" {
			return apiKey
		}
		return env.Getenv(k)
	}
	return &sim.Env{
		API:    env.API,
		FS:     env.FS,
		Clock:  env.Clock,
		Getenv: getenv,
		Getwd:  env.Getwd,
		Rand:   env.Rand,
	}
}
