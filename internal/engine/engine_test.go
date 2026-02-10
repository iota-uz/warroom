package engine

import (
	"errors"
	"fmt"
	"testing"

	"github.com/iota-uz/warroom/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Test helpers / mocks ---

// stubFormat is a minimal DebateStructure + ModelRegistry for tests.
// 2 models, 2 rounds, no tools.
type stubFormat struct {
	models []string
	rounds int
}

func newStubFormat() stubFormat {
	return stubFormat{models: []string{"a", "b"}, rounds: 2}
}

func (f stubFormat) RoundCount() int                   { return f.rounds }
func (f stubFormat) RoundName(round int) string        { return fmt.Sprintf("R%d", round) }
func (f stubFormat) SpeakingOrder(round int) []string  { return f.models }
func (f stubFormat) MaxTokens(int) int                 { return 100 }
func (f stubFormat) UseTools(int) bool                 { return false }
func (f stubFormat) DebaterKeys() []string             { return f.models }
func (f stubFormat) ModelID(key string) string          { return "model-" + key }
func (f stubFormat) ModelColor(string) string           { return "" }
func (f stubFormat) ModeratorModelID() string           { return "model-mod" }
func (f stubFormat) SummarizerModelID() string          { return "model-sum" }
func (f stubFormat) VerdictTitle() string               { return "Test Verdict" }
func (f stubFormat) VerdictSynthesisLabel() string      { return "Synthesis" }
func (f stubFormat) VerdictVoteLabel() string           { return "Votes" }

// stubSession is a no-op SessionWriter that records calls.
type stubSession struct {
	dir            string
	topicWritten   string
	roundsWritten  []int
	modelsWritten  []string
	summaryWritten map[int]string
	anonWritten    bool
	verdictWritten bool
	ensureErr      error
	writeErr       error
}

func newStubSession() *stubSession {
	return &stubSession{dir: "/test/session", summaryWritten: make(map[int]string)}
}

func (s *stubSession) EnsureDir() (string, error) {
	if s.ensureErr != nil {
		return "", s.ensureErr
	}
	return s.dir, nil
}
func (s *stubSession) Dir() string { return s.dir }
func (s *stubSession) WriteTopic(topic string) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.topicWritten = topic
	return nil
}
func (s *stubSession) WriteRound(round int, _ string, _ string, _ map[string]string, _ [][]string) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.roundsWritten = append(s.roundsWritten, round)
	return nil
}
func (s *stubSession) WriteRoundModel(_ int, model string, _ string, _ string) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.modelsWritten = append(s.modelsWritten, model)
	return nil
}
func (s *stubSession) WriteRoundSummary(round int, summary string) error {
	s.summaryWritten[round] = summary
	return nil
}
func (s *stubSession) WriteAnonymization(_, _ map[string]string, _ string) error {
	s.anonWritten = true
	return nil
}
func (s *stubSession) WriteVerdict(string, string, map[string]string, map[string]string, float64, []string, string, string, string) error {
	s.verdictWritten = true
	return nil
}
func (s *stubSession) WriteCostReport(string) error      { return nil }
func (s *stubSession) WriteKnowledgeBase([]byte) error   { return nil }

// newTestEngine builds an engine with stub deps, no discovery, and a pre-set topic.
func newTestEngine(topic string) (*Engine, *stubSession) {
	sess := newStubSession()
	api := &openrouter.MockOpenRouterAPI{}
	eng := New(Options{
		API:          api,
		Format:       newStubFormat(),
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: topic,
	})
	// Use trivial prompts so we don't need the real prompts package behavior.
	eng.SystemPromptFunc = func(modelKey string, round int) string {
		return fmt.Sprintf("sys-%s-r%d", modelKey, round)
	}
	eng.RoundPromptFunc = func(modelKey string, round int) string {
		return fmt.Sprintf("user-%s-r%d", modelKey, round)
	}
	return eng, sess
}

// --- Tests: Init ---

func TestInit_NoAPIKey_GoesToAPIKeySetup(t *testing.T) {
	eng, _ := newTestEngine("topic")
	action := eng.Init(false)
	assert.IsType(t, NoneAction{}, action)
	assert.Equal(t, PhaseAPIKeySetup, eng.State().Phase)
}

func TestInit_WithAPIKey_NoTopic_GoesToTopicInput(t *testing.T) {
	eng, _ := newTestEngine("")
	action := eng.Init(true)
	assert.IsType(t, NoneAction{}, action)
	assert.Equal(t, PhaseTopicInput, eng.State().Phase)
}

func TestInit_WithAPIKey_WithTopic_NoDiscovery_GoesToSmokeTest(t *testing.T) {
	eng, _ := newTestEngine("some topic")
	action := eng.Init(true)

	s := eng.State()
	assert.Equal(t, PhaseSmokeTest, s.Phase)
	require.IsType(t, CallAPIAction{}, action)
	call := action.(CallAPIAction)
	assert.Equal(t, "opus", call.ModelKey)
	assert.NotNil(t, call.API, "self-contained: API must be set")
}

func TestInit_WithResume_GoesToResumeLoad(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		ResumeSession: "latest",
	})
	action := eng.Init(true)

	assert.Equal(t, PhaseResumeLoad, eng.State().Phase)
	require.IsType(t, LoadSessionAction{}, action)
	la := action.(LoadSessionAction)
	assert.Equal(t, "latest", la.SessionID)
}

func TestInit_WithTopicFile_GoesToLoadingTopic(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		TopicFilePath: "/tmp/topic.txt",
	})
	action := eng.Init(true)

	assert.Equal(t, PhaseLoadingTopic, eng.State().Phase)
	require.IsType(t, LoadTopicFileAction{}, action)
	assert.Equal(t, "/tmp/topic.txt", action.(LoadTopicFileAction).FilePath)
}

// --- Tests: HandleTopicInput ---

func TestHandleTopicInput_NoDiscovery_GoesToSmokeTest(t *testing.T) {
	eng, _ := newTestEngine("")
	eng.Init(true) // → topic_input
	action := eng.HandleTopicInput("Should we use Go?")

	assert.Equal(t, PhaseSmokeTest, eng.State().Phase)
	assert.Equal(t, "Should we use Go?", eng.State().Topic)
	require.IsType(t, CallAPIAction{}, action)
}

func TestHandleTopicInput_WithDiscovery_GoesToDiscovery(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:     &openrouter.MockOpenRouterAPI{},
		Format:  newStubFormat(),
		Session: sess,
		// NoDiscovery is false by default
	})
	eng.Init(true) // → topic_input
	action := eng.HandleTopicInput("AI safety")

	assert.Equal(t, PhaseDiscovery, eng.State().Phase)
	require.IsType(t, CallDiscoveryAction{}, action)
	da := action.(CallDiscoveryAction)
	assert.NotNil(t, da.API, "self-contained: API must be set")
}

// --- Tests: HandleTopicLoaded ---

func TestHandleTopicLoaded_Success(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		TopicFilePath: "/tmp/t.txt",
		NoDiscovery:   true,
	})
	eng.Init(true) // → loading_topic
	action := eng.HandleTopicLoaded("Loaded topic", nil)

	assert.Equal(t, PhaseSmokeTest, eng.State().Phase)
	assert.Equal(t, "Loaded topic", eng.State().Topic)
	require.IsType(t, CallAPIAction{}, action)
}

func TestHandleTopicLoaded_Error(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		TopicFilePath: "/tmp/missing.txt",
		NoDiscovery:   true,
	})
	eng.Init(true) // → loading_topic
	action := eng.HandleTopicLoaded("", errors.New("file not found"))

	assert.Equal(t, PhaseError, eng.State().Phase)
	require.IsType(t, ErrorAction{}, action)
	assert.Contains(t, eng.State().Err.Error(), "file not found")
}

// --- Tests: Smoke test → Round progression ---

func TestSmokeTestDone_TransitionsToRound0(t *testing.T) {
	eng, sess := newTestEngine("my topic")
	eng.Init(true) // → smoke_test

	action := eng.HandleAPIResult("opus", "OK", 10, 5, nil)

	s := eng.State()
	assert.Equal(t, PhaseRound, s.Phase)
	assert.Equal(t, 0, s.CurrentRound)
	assert.Equal(t, 0, s.CurrentModelIx)
	assert.True(t, sess.anonWritten, "anonymization should be written after smoke test")
	assert.Equal(t, "my topic", sess.topicWritten)

	// Action should be the first model call for round 0.
	require.IsType(t, CallAPIAction{}, action)
	call := action.(CallAPIAction)
	assert.Equal(t, "a", call.ModelKey) // first model in stub order
	assert.NotNil(t, call.API)
}

func TestRoundProgression_AllModels(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0

	// Model "a" completes round 0
	action := eng.HandleAPIResult("a", "response from a", 10, 5, nil)
	s := eng.State()
	assert.Equal(t, PhaseRound, s.Phase)
	assert.Equal(t, 0, s.CurrentRound)
	assert.Equal(t, 1, s.CurrentModelIx)
	require.IsType(t, CallAPIAction{}, action)
	assert.Equal(t, "b", action.(CallAPIAction).ModelKey)

	// Model "b" completes round 0 → summarize
	action = eng.HandleAPIResult("b", "response from b", 10, 5, nil)
	s = eng.State()
	assert.Equal(t, PhaseRoundSummary, s.Phase)
	assert.Equal(t, 0, s.CurrentRound)
	require.IsType(t, SummarizeRoundAction{}, action)
	assert.Equal(t, 0, action.(SummarizeRoundAction).Round)
	assert.NotNil(t, action.(SummarizeRoundAction).API)

	// Round results should be recorded.
	assert.Equal(t, "response from a", s.RoundResults[0]["a"])
	assert.Equal(t, "response from b", s.RoundResults[0]["b"])
}

func TestSummaryDone_TransitionsToAutoMod(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil)
	eng.HandleAPIResult("a", "ra", 1, 1, nil)
	eng.HandleAPIResult("b", "rb", 1, 1, nil) // → round_summary

	action := eng.HandleSummaryDone(0, "Summary of round 0", nil)

	s := eng.State()
	assert.Equal(t, PhaseRoundAutoMod, s.Phase)
	assert.Equal(t, "Summary of round 0", s.RoundSummaries[0])
	require.IsType(t, RunAutoModAction{}, action)
	assert.Equal(t, 0, action.(RunAutoModAction).Round)
	assert.NotNil(t, action.(RunAutoModAction).API)
}

func TestAutoModDone_AdvancesToNextRound(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil)
	eng.HandleAPIResult("a", "ra", 1, 1, nil)
	eng.HandleAPIResult("b", "rb", 1, 1, nil) // → round_summary
	eng.HandleSummaryDone(0, "sum", nil)       // → round_automod

	action := eng.HandleAutoModDone(0, "Continue.", nil)

	s := eng.State()
	assert.Equal(t, PhaseRound, s.Phase)
	assert.Equal(t, 1, s.CurrentRound)
	assert.Equal(t, 0, s.CurrentModelIx)
	require.IsType(t, CallAPIAction{}, action)
	assert.Equal(t, "a", action.(CallAPIAction).ModelKey)
}

// --- Tests: Full debate completion (2 rounds) ---

func TestFullDebate_TwoRounds_Completes(t *testing.T) {
	eng, sess := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0

	// Round 0: a, b
	eng.HandleAPIResult("a", "r0a", 1, 1, nil)
	eng.HandleAPIResult("b", "r0b", 1, 1, nil) // → summary
	eng.HandleSummaryDone(0, "sum0", nil)       // → automod
	eng.HandleAutoModDone(0, "ok", nil)         // → round 1

	// Round 1 (last round): a, b
	eng.HandleAPIResult("a", `{"vote":"YES","confidence":80,"rationale":"good"}`, 1, 1, nil)
	eng.HandleAPIResult("b", `{"vote":"NO","confidence":60,"rationale":"bad"}`, 1, 1, nil)

	// Last round → finishDebate (no summary/automod)
	s := eng.State()
	assert.Equal(t, PhaseComplete, s.Phase)
	assert.True(t, sess.verdictWritten)
}

// --- Tests: Error handling ---

func TestRoundError_ContinuesWithPlaceholder(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0

	// Model "a" errors
	action := eng.HandleAPIResult("a", "", 0, 0, errors.New("rate limited"))

	s := eng.State()
	assert.Equal(t, PhaseRound, s.Phase)
	assert.Equal(t, 0, s.CurrentRound)
	assert.Equal(t, 1, s.CurrentModelIx)
	assert.Contains(t, s.RoundResults[0]["a"], "[MODEL ERROR]")

	// Should move to next model
	require.IsType(t, CallAPIAction{}, action)
	assert.Equal(t, "b", action.(CallAPIAction).ModelKey)
}

func TestSmokeTestError_GoesToErrorPhase(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true) // → smoke_test

	action := eng.HandleAPIResult("opus", "", 0, 0, errors.New("connection refused"))

	assert.Equal(t, PhaseError, eng.State().Phase)
	require.IsType(t, ErrorAction{}, action)
}

func TestSessionDirError_GoesToErrorPhase(t *testing.T) {
	sess := newStubSession()
	sess.ensureErr = errors.New("permission denied")
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.Init(true) // tries to ensure session dir → error

	assert.Equal(t, PhaseError, eng.State().Phase)
	assert.Contains(t, eng.State().Err.Error(), "permission denied")
}

// --- Tests: HandleSessionLoaded (resume) ---

func TestHandleSessionLoaded_Success_ResumesFromRound(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		ResumeSession: "latest",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }
	eng.Init(true) // → resume_loading

	history := map[int]map[string]string{
		0: {"a": "r0a", "b": "r0b"},
		1: {"a": "r1a"}, // partial round 1
	}
	action := eng.HandleSessionLoaded("/sess/dir", "resumed topic", nil, nil, history, map[int]string{}, 1, nil)

	s := eng.State()
	assert.Equal(t, PhaseRound, s.Phase)
	assert.Equal(t, 1, s.CurrentRound)
	assert.Equal(t, 1, s.CurrentModelIx) // picks up after "a"
	assert.Equal(t, "resumed topic", s.Topic)
	require.IsType(t, CallAPIAction{}, action)
	assert.Equal(t, "b", action.(CallAPIAction).ModelKey)
}

func TestHandleSessionLoaded_AlreadyComplete(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		ResumeSession: "latest",
	})
	eng.Init(true)
	action := eng.HandleSessionLoaded("/s", "t", nil, nil, nil, nil, 6, nil)

	assert.Equal(t, PhaseComplete, eng.State().Phase)
	assert.IsType(t, NoneAction{}, action)
}

func TestHandleSessionLoaded_Error(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		ResumeSession: "latest",
	})
	eng.Init(true)
	action := eng.HandleSessionLoaded("", "", nil, nil, nil, nil, 0, errors.New("corrupt"))

	assert.Equal(t, PhaseError, eng.State().Phase)
	require.IsType(t, ErrorAction{}, action)
}

// --- Tests: Discovery ---

func TestDiscovery_NoToolCalls_FinishesAndStartsSmokeTest(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		InitialTopic: "some topic",
		// discovery enabled (default)
	})
	eng.Init(true) // → discovery

	// LLM responds with no tool calls → implicit termination
	action := eng.HandleDiscoveryResult("final brief", nil, 10, 5, nil)

	assert.Equal(t, PhaseSmokeTest, eng.State().Phase)
	require.IsType(t, CallAPIAction{}, action)
}

func TestDiscovery_AskUser_ReturnsAskUserAction(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		InitialTopic: "topic",
	})
	eng.Init(true) // → discovery

	toolCalls := []openai.ToolCall{{
		ID: "tc1",
		Function: openai.FunctionCall{
			Name:      "ask_user",
			Arguments: `{"questions":[{"text":"What scope?","type":"text"}]}`,
		},
	}}
	action := eng.HandleDiscoveryResult("", toolCalls, 10, 5, nil)

	assert.Equal(t, PhaseAskUser, eng.State().Phase)
	require.IsType(t, AskUserAction{}, action)
	ask := action.(AskUserAction)
	assert.Equal(t, "tc1", ask.ToolCallID)
}

func TestDiscovery_UserCancels_FallsBack(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		InitialTopic: "my topic",
	})
	eng.Init(true)
	toolCalls := []openai.ToolCall{{
		ID:       "tc1",
		Function: openai.FunctionCall{Name: "ask_user", Arguments: `{"questions":[]}`},
	}}
	eng.HandleDiscoveryResult("", toolCalls, 1, 1, nil) // → ask_user

	action := eng.HandleUserAnswer("", "", true)

	assert.Equal(t, PhaseSmokeTest, eng.State().Phase)
	assert.Equal(t, "my topic", eng.State().Topic) // topic preserved
	require.IsType(t, CallAPIAction{}, action)
}

func TestDiscovery_UpdateTopic_ModifiesTopic(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		InitialTopic: "original topic",
	})
	eng.Init(true) // → discovery

	toolCalls := []openai.ToolCall{{
		ID:       "tc1",
		Function: openai.FunctionCall{Name: "update_topic", Arguments: `{"old_text":"","new_text":"updated topic"}`},
	}}
	action := eng.HandleDiscoveryResult("", toolCalls, 1, 1, nil)

	assert.Equal(t, "updated topic", eng.State().Topic)
	// Should continue discovery loop
	require.IsType(t, CallDiscoveryAction{}, action)
}

func TestDiscoveryError_GoesToErrorPhase(t *testing.T) {
	sess := newStubSession()
	eng := New(Options{
		API:          &openrouter.MockOpenRouterAPI{},
		Format:       newStubFormat(),
		Session:      sess,
		InitialTopic: "topic",
	})
	eng.Init(true) // → discovery
	action := eng.HandleDiscoveryResult("", nil, 0, 0, errors.New("timeout"))

	assert.Equal(t, PhaseError, eng.State().Phase)
	require.IsType(t, ErrorAction{}, action)
}

// --- Tests: Actions are self-contained ---

func TestActions_CarryDependencies(t *testing.T) {
	api := &openrouter.MockOpenRouterAPI{}
	sess := newStubSession()
	eng := New(Options{
		API:          api,
		Format:       newStubFormat(),
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	// Init → smoke test CallAPIAction
	smokeAction := eng.Init(true)
	require.IsType(t, CallAPIAction{}, smokeAction)
	assert.Same(t, api, smokeAction.(CallAPIAction).API)

	// Smoke → round 0
	roundAction := eng.HandleAPIResult("opus", "OK", 1, 1, nil)
	require.IsType(t, CallAPIAction{}, roundAction)
	assert.Same(t, api, roundAction.(CallAPIAction).API)

	// Complete round 0 → SummarizeRoundAction
	eng.HandleAPIResult("a", "ra", 1, 1, nil)
	sumAction := eng.HandleAPIResult("b", "rb", 1, 1, nil)
	require.IsType(t, SummarizeRoundAction{}, sumAction)
	assert.Same(t, api, sumAction.(SummarizeRoundAction).API)

	// Summary → RunAutoModAction
	modAction := eng.HandleSummaryDone(0, "sum", nil)
	require.IsType(t, RunAutoModAction{}, modAction)
	assert.Same(t, api, modAction.(RunAutoModAction).API)
}

func TestCallWithToolsAction_CarriesExecutorAndCostTracker(t *testing.T) {
	api := &openrouter.MockOpenRouterAPI{}
	sess := newStubSession()
	var prepared bool
	tools := NewDefaultToolRegistry(nil, func(int, map[int]map[string]string) {
		prepared = true
	})
	// Use a format that enables tools.
	fmt := stubFormatWithTools{stubFormat: newStubFormat()}
	eng := New(Options{
		API:          api,
		Format:       fmt,
		Session:      sess,
		Tools:        tools,
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	eng.Init(true)
	action := eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0

	require.IsType(t, CallWithToolsAction{}, action)
	cta := action.(CallWithToolsAction)
	assert.Same(t, api, cta.API)
	assert.NotNil(t, cta.CostTracker)
	assert.True(t, prepared, "PrepareForRound should have been called")
}

type stubFormatWithTools struct{ stubFormat }

func (stubFormatWithTools) UseTools(int) bool { return true }

func TestLoadSessionAction_CarriesLoader(t *testing.T) {
	sess := newStubSession()
	loader := &mockLoader{}
	eng := New(Options{
		API:           &openrouter.MockOpenRouterAPI{},
		Format:        newStubFormat(),
		Session:       sess,
		SessionLoader: loader,
		ResumeSession: "latest",
	})
	action := eng.Init(true)

	require.IsType(t, LoadSessionAction{}, action)
	assert.Same(t, loader, action.(LoadSessionAction).Loader)
}

type mockLoader struct{}

func (m *mockLoader) Load(string) (string, string, map[string]string, map[string]string, map[int]map[string]string, map[int]string, int, error) {
	return "", "", nil, nil, nil, nil, 0, nil
}

// --- Tests: State snapshot ---

func TestState_CapturesAllFields(t *testing.T) {
	eng, _ := newTestEngine("test topic")
	eng.Init(true) // → smoke_test

	s := eng.State()
	assert.Equal(t, PhaseSmokeTest, s.Phase)
	assert.Equal(t, "test topic", s.Topic)
	assert.Equal(t, "/test/session", s.SessionDir)
	assert.Equal(t, 0, s.CurrentRound)
	assert.NotEmpty(t, s.LogLines)
	assert.Contains(t, s.StatusLine, "smoke")
}

func TestState_AfterError(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "", 0, 0, errors.New("boom"))

	s := eng.State()
	assert.Equal(t, PhaseError, s.Phase)
	assert.EqualError(t, s.Err, "boom")
}

// --- Tests: Activity tracking ---

func TestActivities_RecordModelCalls(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0
	eng.HandleAPIResult("a", "response", 1, 1, nil)

	activities := eng.State().Activities
	// Should have: system "Smoke test OK", calling "a" (replaced by done "a")
	var modelActs []Activity
	for _, a := range activities {
		if a.ModelKey == "a" {
			modelActs = append(modelActs, a)
		}
	}
	require.NotEmpty(t, modelActs)
	last := modelActs[len(modelActs)-1]
	assert.Equal(t, "done", last.Status)
	assert.Equal(t, 0, last.Round)
	assert.Equal(t, len("response"), last.CharCount)
}

func TestActivities_CallingReplacedByDone(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 1, 1, nil) // smoke → round 0

	// After runCurrentModel, there's a "calling" entry for "a".
	var callingCount int
	for _, a := range eng.State().Activities {
		if a.ModelKey == "a" && a.Status == "calling" {
			callingCount++
		}
	}
	assert.Equal(t, 1, callingCount)

	// After HandleAPIResult, "calling" is replaced by "done".
	eng.HandleAPIResult("a", "done response", 1, 1, nil)
	callingCount = 0
	doneCount := 0
	for _, a := range eng.State().Activities {
		if a.ModelKey == "a" {
			if a.Status == "calling" {
				callingCount++
			}
			if a.Status == "done" {
				doneCount++
			}
		}
	}
	assert.Equal(t, 0, callingCount, "calling entry should be replaced")
	assert.Equal(t, 1, doneCount)
}

// --- Tests: Cost tracking ---

func TestCostTracking_RecordsTokens(t *testing.T) {
	eng, _ := newTestEngine("topic")
	eng.Init(true)
	eng.HandleAPIResult("opus", "OK", 100, 50, nil)

	s := eng.State()
	assert.Equal(t, 100, s.PromptTokens)
	assert.Equal(t, 50, s.CompletionTokens)
}

// --- Tests: HandleAPIKeySet ---

func TestHandleAPIKeySet_ResetsToInit(t *testing.T) {
	eng, _ := newTestEngine("")
	eng.Init(false) // → api_key_setup
	action := eng.HandleAPIKeySet()

	assert.IsType(t, NoneAction{}, action)
	assert.Equal(t, PhaseInit, eng.State().Phase)
}
