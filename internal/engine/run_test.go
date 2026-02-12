package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun_FullDebate_Completes(t *testing.T) {
	sess := newStubSession()
	callCount := 0
	api := &openrouter.MockOpenRouterAPI{
		CallFn: func(modelKey string, _ []openrouter.Message, _ int) (string, int, int, error) {
			callCount++
			switch modelKey {
			case "opus":
				return "OK", 1, 1, nil
			case "summarizer":
				return "Round summary", 1, 1, nil
			case "moderator":
				return "Continue.", 1, 1, nil
			default:
				// Debater models: return vote JSON for last round, text otherwise
				return `{"vote":"YES","confidence":80,"rationale":"good"}`, 10, 5, nil
			}
		},
	}

	eng := New(Options{
		API:          api,
		Format:       newStubFormat(), // 2 models, 2 rounds
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: "Is Go the best language?",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	result, err := eng.Run(context.Background())
	require.NoError(t, err)

	assert.Equal(t, PhaseComplete, eng.Phase())
	assert.NotEmpty(t, result.Verdict)
	assert.True(t, sess.verdictWritten)
	assert.NotEmpty(t, result.RoundResults)
	assert.NotEmpty(t, result.LogLines)
	// 2 rounds × 2 models = 4 debater calls + 1 smoke + 1 summary + 1 automod = 7
	assert.Equal(t, 7, callCount)
}

func TestRun_ContextCancellation_Stops(t *testing.T) {
	sess := newStubSession()
	ctx, cancel := context.WithCancel(context.Background())
	callCount := 0
	api := &openrouter.MockOpenRouterAPI{
		CallFn: func(_ string, _ []openrouter.Message, _ int) (string, int, int, error) {
			callCount++
			if callCount >= 2 {
				cancel() // cancel after smoke test
			}
			return "OK", 1, 1, nil
		},
	}

	eng := New(Options{
		API:          api,
		Format:       newStubFormat(),
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	_, err := eng.Run(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cancel")
}

func TestRun_APIError_Propagates(t *testing.T) {
	sess := newStubSession()
	api := &openrouter.MockOpenRouterAPI{
		CallFn: func(modelKey string, _ []openrouter.Message, _ int) (string, int, int, error) {
			if modelKey == "opus" {
				return "", 0, 0, errors.New("connection refused")
			}
			return "OK", 1, 1, nil
		},
	}

	eng := New(Options{
		API:          api,
		Format:       newStubFormat(),
		Session:      sess,
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	_, err := eng.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "connection refused")
}

func TestRun_WithToolsAction(t *testing.T) {
	sess := newStubSession()
	api := &openrouter.MockOpenRouterAPI{
		CallFn: func(modelKey string, _ []openrouter.Message, _ int) (string, int, int, error) {
			switch modelKey {
			case "opus":
				return "OK", 1, 1, nil
			case "summarizer":
				return "summary", 1, 1, nil
			case "moderator":
				return "ok", 1, 1, nil
			}
			return `{"vote":"YES","confidence":80,"rationale":"good"}`, 1, 1, nil
		},
		CallWithToolsFn: func(_ string, _ []openrouter.Message, _ int, _ int, _ openrouter.ToolExecutor, _ bool, _ *openrouter.CostTracker, _ func(int, string, int, int)) (string, string, error) {
			return "tool response", "", nil
		},
	}

	fmt := stubFormatWithTools{stubFormat: newStubFormat()}
	eng := New(Options{
		API:          api,
		Format:       fmt,
		Session:      sess,
		Tools:        NewDefaultToolRegistry(nil, func(int, map[int]map[string]string) {}),
		NoDiscovery:  true,
		InitialTopic: "topic",
	})
	eng.SystemPromptFunc = func(string, int) string { return "sys" }
	eng.RoundPromptFunc = func(string, int) string { return "user" }

	result, err := eng.Run(context.Background())
	require.NoError(t, err)
	assert.Equal(t, PhaseComplete, eng.Phase())
	assert.NotEmpty(t, result.Verdict)
}

func TestRun_NoTopic_Errors(t *testing.T) {
	sess := newStubSession()
	api := &openrouter.MockOpenRouterAPI{}

	eng := New(Options{
		API:         api,
		Format:      newStubFormat(),
		Session:     sess,
		NoDiscovery: true,
		// No InitialTopic — engine goes to PhaseTopicInput, returns NoneAction.
		// Run() should detect stall and return error.
	})

	_, err := eng.Run(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "stalled")
}
