package openrouter

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockCaller_WithResponses(t *testing.T) {
	mock := NewMockCaller().WithResponses([]MockResponse{
		{Content: "first", Prompt: 1, Complete: 2},
		{Content: "second", Prompt: 3, Complete: 4},
	})
	content, pt, ct, err := mock.Call("gpt", []Message{{Role: "user", Content: "hi"}}, 100)
	require.NoError(t, err)
	assert.Equal(t, "first", content)
	assert.Equal(t, 1, pt)
	assert.Equal(t, 2, ct)
	content, pt, ct, err = mock.Call("opus", nil, 200)
	require.NoError(t, err)
	assert.Equal(t, "second", content)
	assert.Equal(t, 3, pt)
	assert.Equal(t, 4, ct)
	content, pt, ct, err = mock.Call("gpt", nil, 0)
	require.NoError(t, err)
	assert.Empty(t, content)
	assert.Equal(t, 0, pt)
	assert.Equal(t, 0, ct)
	recs := mock.Records()
	require.Len(t, recs, 3)
	assert.Equal(t, "gpt", recs[0].ModelKey)
	assert.Equal(t, 100, recs[0].MaxTokens)
	assert.Equal(t, "opus", recs[1].ModelKey)
	assert.Equal(t, 200, recs[1].MaxTokens)
}

func TestMockCaller_WithFunc(t *testing.T) {
	mock := NewMockCaller().WithFunc(func(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
		if modelKey == "fail" {
			return "", 0, 0, errors.New("injected")
		}
		return "ok", 10, 20, nil
	})
	content, _, _, err := mock.Call("gpt", nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "ok", content)
	_, _, _, err = mock.Call("fail", nil, 0)
	require.Error(t, err)
	assert.Equal(t, "injected", err.Error())
}

func TestMockCaller_LastUserContent(t *testing.T) {
	mock := NewMockCaller().WithResponses([]MockResponse{{Content: "reply"}})
	_, _, _, _ = mock.Call("gpt", []Message{{Role: "user", Content: "hello"}}, 0)
	assert.Equal(t, "hello", mock.LastUserContent())
}

func TestMockCaller_Adversarial(t *testing.T) {
	t.Run("Call with nil messages", func(t *testing.T) {
		mock := NewMockCaller().WithResponses([]MockResponse{{Content: "ok"}})
		content, pt, ct, err := mock.Call("gpt", nil, 100)
		require.NoError(t, err)
		assert.Equal(t, "ok", content)
		assert.Equal(t, 0, pt)
		assert.Equal(t, 0, ct)
	})
	t.Run("Records after Reset", func(t *testing.T) {
		mock := NewMockCaller().WithResponses([]MockResponse{{Content: "x"}})
		_, _, _, _ = mock.Call("gpt", nil, 0)
		mock.Reset()
		assert.Empty(t, mock.Records())
	})
}

func TestMockCaller_AssertNumCalls(t *testing.T) {
	mock := NewMockCaller().WithResponses([]MockResponse{{Content: "x"}})
	_, _, _, _ = mock.Call("gpt", nil, 0)
	require.NoError(t, mock.AssertNumCalls(1))
	assert.Error(t, mock.AssertNumCalls(2))
}
