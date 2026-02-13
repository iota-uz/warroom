package openrouter

import (
	"os"
	"testing"

	openai "github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCachingAPI_Call_HitMiss(t *testing.T) {
	dir := t.TempDir()
	callCount := 0
	inner := &MockOpenRouterAPI{
		CallFn: func(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
			callCount++
			return "response-" + modelKey, 10, 5, nil
		},
	}
	api, err := NewCachingAPI(inner, dir)
	require.NoError(t, err)

	// First call — miss
	content, pt, ct, err := api.Call("gpt", []Message{{Role: "user", Content: "hello"}}, 100)
	require.NoError(t, err)
	assert.Equal(t, "response-gpt", content)
	assert.Equal(t, 10, pt)
	assert.Equal(t, 5, ct)
	assert.Equal(t, 1, callCount)
	assert.Equal(t, int64(0), api.Stats().Hits)
	assert.Equal(t, int64(1), api.Stats().Misses)

	// Second call — hit (same params)
	content2, pt2, ct2, err := api.Call("gpt", []Message{{Role: "user", Content: "hello"}}, 100)
	require.NoError(t, err)
	assert.Equal(t, "response-gpt", content2)
	assert.Equal(t, 10, pt2)
	assert.Equal(t, 5, ct2)
	assert.Equal(t, 1, callCount) // inner NOT called again
	assert.Equal(t, int64(1), api.Stats().Hits)
	assert.Equal(t, int64(1), api.Stats().Misses)

	// Different params — miss
	content3, _, _, err := api.Call("gpt", []Message{{Role: "user", Content: "different"}}, 100)
	require.NoError(t, err)
	assert.Equal(t, "response-gpt", content3)
	assert.Equal(t, 2, callCount)
	assert.Equal(t, int64(1), api.Stats().Hits)
	assert.Equal(t, int64(2), api.Stats().Misses)
}

func TestCachingAPI_CallWithTools_HitMiss(t *testing.T) {
	dir := t.TempDir()
	callCount := 0
	inner := &MockOpenRouterAPI{
		CallWithToolsFn: func(_ string, _ []Message, _ int, _ int, _ ToolExecutor, _ bool, _ *CostTracker, _ func(int, string, int, int)) (string, string, error) {
			callCount++
			return "tool-content", "tool-reasoning", nil
		},
	}
	api, err := NewCachingAPI(inner, dir)
	require.NoError(t, err)

	msgs := []Message{{Role: "user", Content: "test"}}

	// Miss
	c, r, err := api.CallWithTools("gpt", msgs, 100, 0, nil, true, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "tool-content", c)
	assert.Equal(t, "tool-reasoning", r)
	assert.Equal(t, 1, callCount)

	// Hit
	c2, r2, err := api.CallWithTools("gpt", msgs, 100, 0, nil, true, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "tool-content", c2)
	assert.Equal(t, "tool-reasoning", r2)
	assert.Equal(t, 1, callCount) // NOT called again
}

func TestCachingAPI_CallDiscoveryStep_HitMiss(t *testing.T) {
	dir := t.TempDir()
	callCount := 0
	inner := &MockOpenRouterAPI{
		CallDiscoveryStepFn: func(_ []DiscoveryMessage, _ []openai.Tool, _ int) (string, []openai.ToolCall, int, int, error) {
			callCount++
			return "disc-content", nil, 5, 3, nil
		},
	}
	api, err := NewCachingAPI(inner, dir)
	require.NoError(t, err)

	msgs := []DiscoveryMessage{{Role: "user", Content: "test"}}

	// Miss
	c, tc, pt, ct, err := api.CallDiscoveryStep(msgs, nil, 100)
	require.NoError(t, err)
	assert.Equal(t, "disc-content", c)
	assert.Nil(t, tc)
	assert.Equal(t, 5, pt)
	assert.Equal(t, 3, ct)
	assert.Equal(t, 1, callCount)

	// Hit
	_, _, _, _, err = api.CallDiscoveryStep(msgs, nil, 100)
	require.NoError(t, err)
	assert.Equal(t, 1, callCount)
}

func TestCachingAPI_KeyStability(t *testing.T) {
	// Verify same inputs produce same keys across calls.
	msgs := []Message{{Role: "user", Content: "hello"}}
	key1 := (&CachingAPI{}).cacheKey("call", "gpt", msgs, 100, nil)
	key2 := (&CachingAPI{}).cacheKey("call", "gpt", msgs, 100, nil)
	assert.Equal(t, key1, key2)

	// Different inputs produce different keys.
	key3 := (&CachingAPI{}).cacheKey("call", "opus", msgs, 100, nil)
	assert.NotEqual(t, key1, key3)
}

func TestCachingAPI_Clear(t *testing.T) {
	dir := t.TempDir()
	inner := &MockOpenRouterAPI{
		CallFn: func(_ string, _ []Message, _ int) (string, int, int, error) {
			return "resp", 1, 1, nil
		},
	}
	api, err := NewCachingAPI(inner, dir)
	require.NoError(t, err)

	// Populate cache
	_, _, _, err = api.Call("gpt", []Message{{Role: "user", Content: "test"}}, 100)
	require.NoError(t, err)

	// Verify files exist
	entries, _ := os.ReadDir(dir)
	assert.NotEmpty(t, entries)

	// Clear
	require.NoError(t, api.Clear())

	entries, _ = os.ReadDir(dir)
	assert.Empty(t, entries)
}

func TestCachingAPI_ErrorNotCached(t *testing.T) {
	dir := t.TempDir()
	callCount := 0
	inner := &MockOpenRouterAPI{
		CallFn: func(_ string, _ []Message, _ int) (string, int, int, error) {
			callCount++
			return "", 0, 0, assert.AnError
		},
	}
	api, err := NewCachingAPI(inner, dir)
	require.NoError(t, err)

	msgs := []Message{{Role: "user", Content: "test"}}

	// Error — should not be cached
	_, _, _, err = api.Call("gpt", msgs, 100)
	assert.Error(t, err)
	assert.Equal(t, 1, callCount)

	// Second call — should hit inner again (not cached)
	_, _, _, err = api.Call("gpt", msgs, 100)
	assert.Error(t, err)
	assert.Equal(t, 2, callCount)
}
