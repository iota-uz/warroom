package tui

import (
	"testing"

	"github.com/iota-uz/warroom/internal/engine"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewModel_HasEngineAndAPI(t *testing.T) {
	m := NewModel(ModelOpts{})
	assert.NotNil(t, m.Engine)
	assert.NotNil(t, m.Engine.API())
}

func TestModel_Update_InitMsg_TransitionsToTopicInput(t *testing.T) {
	m := NewModel(ModelOpts{
		API:             &openrouter.MockOpenRouterAPI{},
		SkipAPIKeyCheck: true,
	})
	updated, cmd := m.Update(initMsg{})
	require.NotNil(t, cmd)
	out := updated.(Model)

	s := out.Engine.State()
	assert.Equal(t, engine.PhaseTopicInput, s.Phase)
	assert.Contains(t, s.StatusLine, "mission or topic")
}

func TestModel_Update_InitMsg_WithResumeSession_ReturnsLoadResumeCmd(t *testing.T) {
	loaded := false
	loader := &mockSessionLoader{
		loadFn: func(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) {
			loaded = true
			return "/tmp/sess", "resumed topic", nil, nil, make(map[int]map[string]string), make(map[int]string), 0, nil
		},
	}
	m := NewModel(ModelOpts{
		ResumeSession:   "latest",
		API:             &openrouter.MockOpenRouterAPI{},
		SkipAPIKeyCheck: true,
	})
	m.Engine.SetSessionLoader(loader)
	updated, cmd := m.Update(initMsg{})
	require.NotNil(t, cmd)
	out := updated.(Model)

	s := out.Engine.State()
	assert.Equal(t, engine.PhaseResumeLoad, s.Phase)

	// Run the Cmd to simulate async load.
	msg := cmd()
	sl, ok := msg.(SessionLoadedMsg)
	require.True(t, ok)
	require.NoError(t, sl.Err)
	assert.True(t, loaded)
	assert.Equal(t, "resumed topic", sl.Topic)
}

func TestEngine_PromptOverrides_AreUsed(t *testing.T) {
	memFS := sim.NewMemFS()
	eng := engine.New(engine.Options{
		API:          &openrouter.MockOpenRouterAPI{},
		NoDiscovery:  true,
		InitialTopic: "test topic",
		Session:      engine.NewDefaultSessionWriter(memFS, sim.WallClock{}, "/tmp"),
	})
	eng.SystemPromptFunc = func(modelKey string, round int) string {
		return "injected system prompt"
	}
	eng.RoundPromptFunc = func(modelKey string, round int) string {
		return "injected user prompt"
	}

	// Init → should start smoke test (topic set + noDiscovery).
	action := eng.Init(true)
	require.IsType(t, engine.CallAPIAction{}, action)

	// Complete smoke test → enters round 0.
	action = eng.HandleAPIResult("opus", "OK", 10, 5, nil)
	s := eng.State()
	require.Equal(t, engine.PhaseRound, s.Phase)

	// Action should contain our injected prompts (no tools → CallAPIAction).
	callAction, ok := action.(engine.CallAPIAction)
	require.True(t, ok)
	assert.Equal(t, "injected system prompt", callAction.Messages[0].Content)
	assert.Equal(t, "injected user prompt", callAction.Messages[1].Content)
}

func TestGetState_ReturnsSimModelState(t *testing.T) {
	m := NewModel(ModelOpts{
		API:             &openrouter.MockOpenRouterAPI{},
		SkipAPIKeyCheck: true,
		InitialTopic:    "test",
		NoDiscovery:     true,
	})
	updated, _ := m.Update(initMsg{})
	out := updated.(Model)

	state := out.GetState()
	assert.Equal(t, string(engine.PhaseSmokeTest), state.Phase)
	assert.Equal(t, "test", state.Topic)
	assert.NotEmpty(t, state.SessionDir)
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
