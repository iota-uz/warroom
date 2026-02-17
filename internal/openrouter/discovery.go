package openrouter

import (
	"context"
	"fmt"

	"github.com/iota-uz/warroom/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

// DiscoveryMessage wraps openai.ChatCompletionMessage for multi-turn discovery.
// We use the raw openai type because the simple Message struct can't represent
// tool_calls (assistant) or tool results (tool role with ToolCallID).
type DiscoveryMessage = openai.ChatCompletionMessage

// NewDiscoveryMessages creates the initial message list from system+user content.
func NewDiscoveryMessages(system, user string) []DiscoveryMessage {
	return []DiscoveryMessage{
		{Role: openai.ChatMessageRoleSystem, Content: system},
		{Role: openai.ChatMessageRoleUser, Content: user},
	}
}

// AppendToolResult appends an assistant message (with tool_calls) and the tool result
// messages to the discovery conversation.
func AppendToolResult(
	msgs []DiscoveryMessage,
	assistantContent string,
	toolCalls []openai.ToolCall,
	results map[string]string, // toolCallID -> result content
) []DiscoveryMessage {
	// Assistant message with tool calls
	msgs = append(msgs, DiscoveryMessage{
		Role:      openai.ChatMessageRoleAssistant,
		Content:   assistantContent,
		ToolCalls: toolCalls,
	})

	// Tool result messages
	for _, tc := range toolCalls {
		result := results[tc.ID]
		msgs = append(msgs, DiscoveryMessage{
			Role:       openai.ChatMessageRoleTool,
			Content:    result,
			ToolCallID: tc.ID,
		})
	}

	return msgs
}

// CallDiscoveryStep makes a single discovery API call with tools.
// It returns EITHER text content OR tool calls — the caller drives the loop.
// Uses []DiscoveryMessage (openai.ChatCompletionMessage) directly to support
// tool call/result messages in the conversation history.
func CallDiscoveryStep(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (
	content string,
	toolCalls []openai.ToolCall,
	promptTokens, completionTokens int,
	err error,
) {
	client, err := openRouterClient()
	if err != nil {
		return "", nil, 0, 0, err
	}

	modelSpec, err := config.ModelByKey("opus")
	if err != nil {
		return "", nil, 0, 0, err
	}
	modelID := modelSpec.ID
	if maxTokens <= 0 {
		maxTokens = 2000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  messages,
		MaxTokens: maxTokens,
	}

	if len(tools) > 0 {
		req.Tools = tools
		req.ToolChoice = "auto"
	}

	type callResult struct {
		resp openai.ChatCompletionResponse
	}
	result, err := retryCall(func() (callResult, error) {
		r, e := client.CreateChatCompletion(context.Background(), req)
		return callResult{r}, e
	})
	if err != nil {
		return "", nil, 0, 0, err
	}
	resp := result.resp
	if len(resp.Choices) == 0 {
		return "", nil, 0, 0, fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	promptTokens = resp.Usage.PromptTokens
	completionTokens = resp.Usage.CompletionTokens

	if len(choice.Message.ToolCalls) > 0 {
		return choice.Message.Content, choice.Message.ToolCalls, promptTokens, completionTokens, nil
	}

	return choice.Message.Content, nil, promptTokens, completionTokens, nil
}
