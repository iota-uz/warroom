package openrouter

// ChatCaller performs a single chat completion. Used for dependency injection so
// tests can mock LLM calls without hitting the real API.
type ChatCaller interface {
	Call(modelKey string, messages []Message, maxTokens int) (content string, promptTokens, completionTokens int, err error)
}

// LiveCaller implements ChatCaller by calling the real OpenRouter API.
type LiveCaller struct{}

// Call sends a chat completion request to OpenRouter and returns content and token counts.
func (LiveCaller) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	return Call(modelKey, messages, maxTokens)
}

// APICaller implements ChatCaller by delegating to an OpenRouterAPI (e.g. for simulation or testing).
type APICaller struct {
	API OpenRouterAPI
}

// Call delegates to the wrapped API.
func (c APICaller) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	return c.API.Call(modelKey, messages, maxTokens)
}
