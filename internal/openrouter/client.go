package openrouter

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/iota-uz/warroom2/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

const openRouterBaseURL = "https://openrouter.ai/api/v1"

// Message is a chat message (role + content) for the OpenRouter API.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// CostTracker accumulates token usage for cost reporting.
type CostTracker struct {
	PromptTokens     int
	CompletionTokens int
}

func (c *CostTracker) Record(prompt, completion int) {
	c.PromptTokens += prompt
	c.CompletionTokens += completion
}

func (c *CostTracker) TotalCost() float64 {
	const inputPerM = 2.0
	const outputPerM = 10.0
	return float64(c.PromptTokens)/1e6*inputPerM + float64(c.CompletionTokens)/1e6*outputPerM
}

// openRouterClient returns a go-openai client configured for OpenRouter.
func openRouterClient() (*openai.Client, error) {
	apiKey := config.APIKey(nil)
	if apiKey == "" {
		return nil, fmt.Errorf("OPENROUTER_API_KEY not set")
	}
	cfg := openai.DefaultConfig(apiKey)
	cfg.BaseURL = openRouterBaseURL
	// Add OpenRouter-specific headers via custom transport
	cfg.HTTPClient = &http.Client{
		Timeout: 600 * time.Second,
		Transport: &openRouterTransport{
			base:   http.DefaultTransport,
			apiKey: apiKey,
		},
	}
	return openai.NewClientWithConfig(cfg), nil
}

type openRouterTransport struct {
	base   http.RoundTripper
	apiKey string
}

func (t *openRouterTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.apiKey)
	req.Header.Set("HTTP-Referer", "https://warroom.local")
	req.Header.Set("X-Title", "War Room Debate")
	return t.base.RoundTrip(req)
}

func messagesToOpenAI(msgs []Message) []openai.ChatCompletionMessage {
	out := make([]openai.ChatCompletionMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, openai.ChatCompletionMessage{
			Role:    m.Role,
			Content: m.Content,
		})
	}
	return out
}

// Call sends a chat completion request and returns content and token counts.
func Call(modelKey string, messages []Message, maxTokens int) (content string, promptTokens, completionTokens int, err error) {
	client, err := openRouterClient()
	if err != nil {
		return "", 0, 0, err
	}
	modelID := config.Models[modelKey]
	if modelID == "" {
		modelID = config.ModeratorModel
	}
	if maxTokens <= 0 {
		maxTokens = 16000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  messagesToOpenAI(messages),
		MaxTokens: maxTokens,
	}
	resp, err := client.CreateChatCompletion(context.Background(), req)
	if err != nil {
		return "", 0, 0, err
	}
	if len(resp.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("no choices in response")
	}
	content = resp.Choices[0].Message.Content
	promptTokens = resp.Usage.PromptTokens
	completionTokens = resp.Usage.CompletionTokens
	return content, promptTokens, completionTokens, nil
}
