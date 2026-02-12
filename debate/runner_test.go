package debate

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Mock Provider ---

type mockProvider struct {
	callFn          func(ctx context.Context, modelID string, messages []Message, maxTokens int) (CallResult, error)
	callWithToolsFn func(ctx context.Context, modelID string, messages []Message, maxTokens int, tools []ToolSchema) (ToolCallResult, error)
}

func (m *mockProvider) Call(ctx context.Context, modelID string, messages []Message, maxTokens int) (CallResult, error) {
	if m.callFn != nil {
		return m.callFn(ctx, modelID, messages, maxTokens)
	}
	return CallResult{Content: "OK", PromptTokens: 1, CompletionTokens: 1}, nil
}

func (m *mockProvider) CallWithTools(ctx context.Context, modelID string, messages []Message, maxTokens int, tools []ToolSchema) (ToolCallResult, error) {
	if m.callWithToolsFn != nil {
		return m.callWithToolsFn(ctx, modelID, messages, maxTokens, tools)
	}
	return ToolCallResult{Content: "OK", PromptTokens: 1, CompletionTokens: 1}, nil
}

func (m *mockProvider) CallDiscovery(_ context.Context, _ string, _ []DiscoveryMessage, _ int, _ []ToolSchema) (ToolCallResult, error) {
	return ToolCallResult{Content: "done"}, nil
}

// --- Mock Steps ---

// echoStep is a minimal step that emits a single CallLLMAction and returns DoneAction.
type echoStep struct {
	name    string
	modelID string
}

func (s *echoStep) Name() string { return s.name }

func (s *echoStep) Init(state *State) Action {
	state.Phase = PhaseRound
	return CallLLMAction{
		ModelID:   s.modelID,
		Messages:  []Message{{Role: "user", Content: "test"}},
		MaxTokens: 10,
		Tag:       s.name,
	}
}

func (s *echoStep) Handle(state *State, result Result) Action {
	r, ok := result.(LLMResult)
	if !ok || r.Err != nil {
		state.SetError(errors.New("unexpected result"))
		return ErrorAction{Err: state.Err}
	}
	state.Log(s.name + ": " + r.Content)
	return DoneAction{}
}

// persistStep emits a PersistAction and then DoneAction.
type persistStep struct {
	topic string
}

func (s *persistStep) Name() string { return "persist" }

func (s *persistStep) Init(state *State) Action {
	state.Topic = s.topic
	return PersistAction{Op: PersistTopic}
}

func (s *persistStep) Handle(_ *State, _ Result) Action {
	return DoneAction{}
}

// --- Tests ---

func TestRun_MinimalPipeline(t *testing.T) {
	provider := &mockProvider{}
	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "step-1",
		New:      func() Step { return &echoStep{name: "step-1", modelID: "test-model"} },
	})
	pipeline.Append(StepDef{
		StepName: "step-2",
		New:      func() Step { return &echoStep{name: "step-2", modelID: "test-model"} },
	})

	agents := &AgentSet{
		Debaters:      []Agent{{Key: "test", ModelID: "test-model"}},
		SpeakingOrder: [][]string{{"test"}},
		RoundNames:    map[int]string{0: "TEST"},
	}

	result, err := Run(context.Background(), pipeline, RunConfig{
		Provider: provider,
		Agents:   agents,
		Session:  NullSession{},
	}, nil)

	require.NoError(t, err)
	assert.Contains(t, result.LogLines, "step-1: OK")
	assert.Contains(t, result.LogLines, "step-2: OK")
}

func TestRun_SkipStep(t *testing.T) {
	provider := &mockProvider{}
	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "should-run",
		New:      func() Step { return &echoStep{name: "should-run", modelID: "test-model"} },
	})
	pipeline.Append(StepDef{
		StepName: "should-skip",
		New:      func() Step { return &echoStep{name: "should-skip", modelID: "test-model"} },
		Skip:     func(*State) bool { return true },
	})
	pipeline.Append(StepDef{
		StepName: "should-also-run",
		New:      func() Step { return &echoStep{name: "should-also-run", modelID: "test-model"} },
	})

	result, err := Run(context.Background(), pipeline, RunConfig{
		Provider: provider,
		Session:  NullSession{},
	}, nil)

	require.NoError(t, err)
	assert.Contains(t, result.LogLines, "should-run: OK")
	assert.NotContains(t, result.LogLines, "should-skip: OK")
	assert.Contains(t, result.LogLines, "should-also-run: OK")
}

func TestRun_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	callCount := 0
	provider := &mockProvider{
		callFn: func(_ context.Context, _ string, _ []Message, _ int) (CallResult, error) {
			callCount++
			if callCount >= 1 {
				cancel()
			}
			return CallResult{Content: "OK"}, nil
		},
	}

	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "step-1",
		New:      func() Step { return &echoStep{name: "step-1", modelID: "m"} },
	})
	pipeline.Append(StepDef{
		StepName: "step-2",
		New:      func() Step { return &echoStep{name: "step-2", modelID: "m"} },
	})

	_, err := Run(ctx, pipeline, RunConfig{
		Provider: provider,
		Session:  NullSession{},
	}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cancel")
}

func TestRun_ProviderError(t *testing.T) {
	provider := &mockProvider{
		callFn: func(_ context.Context, _ string, _ []Message, _ int) (CallResult, error) {
			return CallResult{}, errors.New("connection refused")
		},
	}

	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "failing-step",
		New:      func() Step { return &echoStep{name: "failing", modelID: "m"} },
	})

	_, err := Run(context.Background(), pipeline, RunConfig{
		Provider: provider,
		Session:  NullSession{},
	}, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected result")
}

func TestRun_PersistAction(t *testing.T) {
	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "persist-topic",
		New:      func() Step { return &persistStep{topic: "test topic"} },
	})

	result, err := Run(context.Background(), pipeline, RunConfig{
		Provider: &mockProvider{},
		Session:  NullSession{},
	}, nil)

	require.NoError(t, err)
	assert.Empty(t, result.Verdict)
}

func TestRun_EmptyPipeline(t *testing.T) {
	pipeline := Pipeline{}

	result, err := Run(context.Background(), pipeline, RunConfig{
		Provider: &mockProvider{},
		Session:  NullSession{},
	}, nil)

	require.NoError(t, err)
	assert.Empty(t, result.Verdict)
	assert.Empty(t, result.LogLines)
}

func TestRun_ProgressCallback(t *testing.T) {
	provider := &mockProvider{}
	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "step-1",
		New:      func() Step { return &echoStep{name: "step-1", modelID: "test-model"} },
	})

	var phases []Phase
	onProgress := func(phase Phase, _ string) {
		phases = append(phases, phase)
	}

	_, err := Run(context.Background(), pipeline, RunConfig{
		Provider: provider,
		Session:  NullSession{},
	}, onProgress)

	require.NoError(t, err)
	assert.NotEmpty(t, phases)
	assert.Contains(t, phases, PhaseRound) // echoStep sets PhaseRound
}

func TestRunner_AsyncAPI(t *testing.T) {
	pipeline := Pipeline{}
	pipeline.Append(StepDef{
		StepName: "step-1",
		New:      func() Step { return &echoStep{name: "step-1", modelID: "test-model"} },
	})

	runner := NewRunner(pipeline, RunConfig{
		Provider: &mockProvider{},
		Session:  NullSession{},
	})

	// Init returns the first action.
	action := runner.Init()
	_, isLLM := action.(CallLLMAction)
	assert.True(t, isLLM, "expected CallLLMAction, got %T", action)

	// Handle with a result.
	action = runner.Handle(LLMResult{Content: "OK"})
	_, isDone := action.(NoneAction)
	assert.True(t, isDone, "expected NoneAction (pipeline complete), got %T", action)

	assert.Equal(t, PhaseComplete, runner.State().Phase)
	assert.Contains(t, runner.State().LogLines, "step-1: OK")
}
