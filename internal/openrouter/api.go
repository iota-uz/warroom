package openrouter

import (
	openai "github.com/sashabaranov/go-openai"
)

// OpenRouterAPI is the full API surface used by the TUI (Call, discovery, and tools).
// Implementations can be live (real OpenRouter) or mocks for tests.
type OpenRouterAPI interface {
	Call(modelKey string, messages []Message, maxTokens int) (content string, promptTokens, completionTokens int, err error)
	CallWithResponseFormat(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (content string, promptTokens, completionTokens int, err error)
	CallDiscoveryStep(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (content string, toolCalls []openai.ToolCall, promptTokens, completionTokens int, err error)
	CallWithTools(modelKey string, messages []Message, maxTokens int, roundN int, exec ToolExecutor, useTools bool, costTracker *CostTracker, recordUsage func(roundN int, modelKey string, prompt, completion int)) (content, reasoning string, err error)
}

// liveAPI implements OpenRouterAPI by delegating to the package-level functions.
type liveAPI struct{}

// NewLiveAPI returns the production OpenRouterAPI implementation.
func NewLiveAPI() OpenRouterAPI {
	return liveAPI{}
}

func (liveAPI) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	return Call(modelKey, messages, maxTokens)
}

func (liveAPI) CallWithResponseFormat(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (string, int, int, error) {
	return CallWithResponseFormat(modelKey, messages, maxTokens, responseFormat)
}

func (liveAPI) CallDiscoveryStep(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	return CallDiscoveryStep(messages, tools, maxTokens)
}

func (liveAPI) CallWithTools(modelKey string, messages []Message, maxTokens int, roundN int, exec ToolExecutor, useTools bool, costTracker *CostTracker, recordUsage func(roundN int, modelKey string, prompt, completion int)) (string, string, error) {
	return CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
}
