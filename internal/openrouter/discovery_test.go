package openrouter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	openai "github.com/sashabaranov/go-openai"
)

func TestNewDiscoveryMessages(t *testing.T) {
	msgs := NewDiscoveryMessages("sys", "user")
	require.Len(t, msgs, 2)
	assert.Equal(t, openai.ChatMessageRoleSystem, msgs[0].Role)
	assert.Equal(t, "sys", msgs[0].Content)
	assert.Equal(t, openai.ChatMessageRoleUser, msgs[1].Role)
	assert.Equal(t, "user", msgs[1].Content)
}

func TestAppendToolResult(t *testing.T) {
	msgs := NewDiscoveryMessages("sys", "user")
	toolCalls := []openai.ToolCall{
		{ID: "id1", Type: openai.ToolTypeFunction, Function: openai.FunctionCall{Name: "f1", Arguments: "{}"}},
		{ID: "id2", Type: openai.ToolTypeFunction, Function: openai.FunctionCall{Name: "f2", Arguments: "{}"}},
	}
	results := map[string]string{"id1": "result1", "id2": "result2"}
	out := AppendToolResult(msgs, "assistant said", toolCalls, results)
	require.Len(t, out, 5)
	assert.Equal(t, openai.ChatMessageRoleAssistant, out[2].Role)
	assert.Equal(t, "assistant said", out[2].Content)
	assert.Len(t, out[2].ToolCalls, 2)
	assert.Equal(t, openai.ChatMessageRoleTool, out[3].Role)
	assert.Equal(t, "result1", out[3].Content)
	assert.Equal(t, openai.ChatMessageRoleTool, out[4].Role)
	assert.Equal(t, "result2", out[4].Content)
}
