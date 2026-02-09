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
