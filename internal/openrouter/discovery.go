package openrouter

import (
	"context"
	"fmt"

	"github.com/iota-uz/warroom2/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

// ToolCallInfo holds the details of a single tool call from the model response.
type ToolCallInfo struct {
	ID        string
	Name      string
	Arguments string // raw JSON
}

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
	toolCalls []ToolCallInfo,
	results map[string]string, // toolCallID -> result content
) []DiscoveryMessage {
	// Build openai tool calls for the assistant message
	oaiToolCalls := make([]openai.ToolCall, len(toolCalls))
	for i, tc := range toolCalls {
		oaiToolCalls[i] = openai.ToolCall{
			ID:   tc.ID,
			Type: openai.ToolTypeFunction,
			Function: openai.FunctionCall{
				Name:      tc.Name,
				Arguments: tc.Arguments,
			},
		}
	}

	// Assistant message with tool calls
	msgs = append(msgs, DiscoveryMessage{
		Role:      openai.ChatMessageRoleAssistant,
		Content:   assistantContent,
		ToolCalls: oaiToolCalls,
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
func CallDiscoveryStep(messages []DiscoveryMessage, tools []ToolDefinition, maxTokens int) (
	content string,
	toolCalls []ToolCallInfo,
	promptTokens, completionTokens int,
	err error,
) {
	client, err := openRouterClient()
	if err != nil {
		return "", nil, 0, 0, err
	}

	modelID := config.Models["opus"]
	if modelID == "" {
		modelID = config.ModeratorModel
	}
	if maxTokens <= 0 {
		maxTokens = 2000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  messages,
		MaxTokens: maxTokens,
	}

	if len(tools) > 0 {
		req.Tools = toOpenAITools(tools)
		req.ToolChoice = "auto"
	}

	resp, err := client.CreateChatCompletion(context.Background(), req)
	if err != nil {
		return "", nil, 0, 0, err
	}
	if len(resp.Choices) == 0 {
		return "", nil, 0, 0, fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	promptTokens = resp.Usage.PromptTokens
	completionTokens = resp.Usage.CompletionTokens

	if len(choice.Message.ToolCalls) > 0 {
		for _, tc := range choice.Message.ToolCalls {
			toolCalls = append(toolCalls, ToolCallInfo{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
		content = choice.Message.Content
		return content, toolCalls, promptTokens, completionTokens, nil
	}

	return choice.Message.Content, nil, promptTokens, completionTokens, nil
}
