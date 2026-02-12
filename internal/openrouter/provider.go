package openrouter

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

// Provider adapts the debate.Provider interface to the OpenRouter go-openai client.
// It handles retries, model config defaults, and type conversions.
type Provider struct{}

// NewProvider creates a Provider that makes live OpenRouter API calls.
func NewProvider() *Provider {
	return &Provider{}
}

// Call implements debate.Provider.Call — simple chat completion.
func (p *Provider) Call(ctx context.Context, modelID string, messages []debate.Message, maxTokens int) (debate.CallResult, error) {
	client, err := openRouterClient()
	if err != nil {
		return debate.CallResult{}, err
	}
	if maxTokens <= 0 {
		maxTokens = 16000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  debateMessagesToOpenAI(messages),
		MaxTokens: maxTokens,
	}

	type callResult struct {
		resp openai.ChatCompletionResponse
	}
	result, err := retryCall(func() (callResult, error) {
		r, e := client.CreateChatCompletion(ctx, req)
		return callResult{r}, e
	})
	if err != nil {
		return debate.CallResult{}, err
	}
	resp := result.resp
	if len(resp.Choices) == 0 {
		return debate.CallResult{}, fmt.Errorf("no choices in response")
	}
	return debate.CallResult{
		Content:          resp.Choices[0].Message.Content,
		Reasoning:        resp.Choices[0].Message.ReasoningContent,
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
	}, nil
}

// CallWithTools implements debate.Provider.CallWithTools — single LLM call with tool definitions.
// Returns raw tool calls; the caller (Runner) handles the tool loop.
func (p *Provider) CallWithTools(ctx context.Context, modelID string, messages []debate.Message, maxTokens int, tools []debate.ToolSchema) (debate.ToolCallResult, error) {
	client, err := openRouterClient()
	if err != nil {
		return debate.ToolCallResult{}, err
	}
	if maxTokens <= 0 {
		maxTokens = 16000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  debateMessagesToOpenAI(messages),
		MaxTokens: maxTokens,
	}
	if len(tools) > 0 {
		req.Tools = debateToolSchemasToOpenAI(tools)
		req.ToolChoice = "auto"
	}

	type callResult struct {
		resp openai.ChatCompletionResponse
	}
	result, err := retryCall(func() (callResult, error) {
		r, e := client.CreateChatCompletion(ctx, req)
		return callResult{r}, e
	})
	if err != nil {
		return debate.ToolCallResult{}, err
	}
	resp := result.resp
	if len(resp.Choices) == 0 {
		return debate.ToolCallResult{}, fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	return debate.ToolCallResult{
		Content:          choice.Message.Content,
		Reasoning:        choice.Message.ReasoningContent,
		ToolCalls:        openAIToolCallsToDebate(choice.Message.ToolCalls),
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
	}, nil
}

// CallDiscovery implements debate.Provider.CallDiscovery.
func (p *Provider) CallDiscovery(ctx context.Context, modelID string, messages []debate.DiscoveryMessage, maxTokens int, tools []debate.ToolSchema) (debate.ToolCallResult, error) {
	client, err := openRouterClient()
	if err != nil {
		return debate.ToolCallResult{}, err
	}
	if maxTokens <= 0 {
		maxTokens = 2000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  debateDiscoveryToOpenAI(messages),
		MaxTokens: maxTokens,
	}
	if len(tools) > 0 {
		req.Tools = debateToolSchemasToOpenAI(tools)
		req.ToolChoice = "auto"
	}

	type callResult struct {
		resp openai.ChatCompletionResponse
	}
	result, err := retryCall(func() (callResult, error) {
		r, e := client.CreateChatCompletion(ctx, req)
		return callResult{r}, e
	})
	if err != nil {
		return debate.ToolCallResult{}, err
	}
	resp := result.resp
	if len(resp.Choices) == 0 {
		return debate.ToolCallResult{}, fmt.Errorf("no choices in response")
	}

	choice := resp.Choices[0]
	return debate.ToolCallResult{
		Content:          choice.Message.Content,
		Reasoning:        choice.Message.ReasoningContent,
		ToolCalls:        openAIToolCallsToDebate(choice.Message.ToolCalls),
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
	}, nil
}

// --- Type conversion helpers ---

func debateMessagesToOpenAI(msgs []debate.Message) []openai.ChatCompletionMessage {
	out := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		out[i] = openai.ChatCompletionMessage{Role: m.Role, Content: m.Content}
	}
	return out
}

func debateDiscoveryToOpenAI(msgs []debate.DiscoveryMessage) []openai.ChatCompletionMessage {
	out := make([]openai.ChatCompletionMessage, len(msgs))
	for i, m := range msgs {
		msg := openai.ChatCompletionMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		if len(m.ToolCalls) > 0 {
			msg.ToolCalls = debateToolCallsToOpenAI(m.ToolCalls)
		}
		out[i] = msg
	}
	return out
}

func debateToolSchemasToOpenAI(schemas []debate.ToolSchema) []openai.Tool {
	out := make([]openai.Tool, len(schemas))
	for i, s := range schemas {
		out[i] = openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        s.Name,
				Description: s.Description,
				Parameters:  json.RawMessage(s.Parameters),
			},
		}
	}
	return out
}

func debateToolCallsToOpenAI(tcs []debate.ToolCall) []openai.ToolCall {
	out := make([]openai.ToolCall, len(tcs))
	for i, tc := range tcs {
		out[i] = openai.ToolCall{
			ID:   tc.ID,
			Type: openai.ToolTypeFunction,
			Function: openai.FunctionCall{
				Name:      tc.Name,
				Arguments: tc.Arguments,
			},
		}
	}
	return out
}

func openAIToolCallsToDebate(tcs []openai.ToolCall) []debate.ToolCall {
	if len(tcs) == 0 {
		return nil
	}
	out := make([]debate.ToolCall, len(tcs))
	for i, tc := range tcs {
		out[i] = debate.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		}
	}
	return out
}

// --- Legacy bridge: wrap OpenRouterAPI as debate.Provider ---

// APIBridge wraps a legacy OpenRouterAPI as a debate.Provider.
// This is a migration aid — it delegates Call and CallDiscovery to the old interface,
// but CallWithTools is handled via the new Provider path (direct go-openai client).
type APIBridge struct {
	API OpenRouterAPI
}

// NewAPIBridge wraps an OpenRouterAPI as debate.Provider.
func NewAPIBridge(api OpenRouterAPI) *APIBridge {
	return &APIBridge{API: api}
}

// Call delegates to the legacy API.
func (b *APIBridge) Call(_ context.Context, modelID string, messages []debate.Message, maxTokens int) (debate.CallResult, error) {
	orMsgs := make([]Message, len(messages))
	for i, m := range messages {
		orMsgs[i] = Message{Role: m.Role, Content: m.Content}
	}
	// Legacy API uses model keys, not model IDs. Find the key for this model ID.
	modelKey := modelKeyForID(modelID)
	content, pt, ct, err := b.API.Call(modelKey, orMsgs, maxTokens)
	return debate.CallResult{
		Content:          content,
		PromptTokens:     pt,
		CompletionTokens: ct,
	}, err
}

// CallWithTools delegates to the live client (not the legacy API).
func (b *APIBridge) CallWithTools(ctx context.Context, modelID string, messages []debate.Message, maxTokens int, tools []debate.ToolSchema) (debate.ToolCallResult, error) {
	// Use the new Provider path for tool calls.
	p := &Provider{}
	return p.CallWithTools(ctx, modelID, messages, maxTokens, tools)
}

// CallDiscovery delegates to the legacy API.
func (b *APIBridge) CallDiscovery(_ context.Context, _ string, messages []debate.DiscoveryMessage, maxTokens int, tools []debate.ToolSchema) (debate.ToolCallResult, error) {
	oaiMsgs := debateDiscoveryToOpenAI(messages)
	oaiTools := debateToolSchemasToOpenAI(tools)
	content, toolCalls, pt, ct, err := CallDiscoveryStep(oaiMsgs, oaiTools, maxTokens)
	return debate.ToolCallResult{
		Content:          content,
		ToolCalls:        openAIToolCallsToDebate(toolCalls),
		PromptTokens:     pt,
		CompletionTokens: ct,
	}, err
}

// modelKeyForID finds the config.Models key that maps to the given model ID.
func modelKeyForID(modelID string) string {
	for key, id := range config.Models {
		if id == modelID {
			return key
		}
	}
	// Fallback: use as-is (might be a key already).
	return modelID
}

// --- Tool schema conversion helpers (from openai.Tool to debate.ToolSchema) ---

// ToolSchemasFromOpenAI converts openai.Tool definitions to debate.ToolSchema.
// Used during migration to expose existing tool definitions in the new format.
func ToolSchemasFromOpenAI(tools []openai.Tool) []debate.ToolSchema {
	out := make([]debate.ToolSchema, len(tools))
	for i, t := range tools {
		desc := ""
		name := ""
		var params json.RawMessage
		if t.Function != nil {
			name = t.Function.Name
			desc = t.Function.Description
			if raw, ok := t.Function.Parameters.(json.RawMessage); ok {
				params = raw
			} else if t.Function.Parameters != nil {
				params, _ = json.Marshal(t.Function.Parameters)
			}
		}
		out[i] = debate.ToolSchema{
			Name:        name,
			Description: desc,
			Parameters:  params,
		}
	}
	return out
}
