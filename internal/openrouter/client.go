package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/iota-uz/warroom/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

const (
	maxRetries  = 5
	retryBaseMs = 2000 // 2s, 4s, 8s, 16s, 32s
)

// isRetryable returns true for transient HTTP errors worth retrying.
func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	for _, code := range []string{"500", "502", "503", "429", "timeout", "connection reset"} {
		if strings.Contains(s, code) {
			return true
		}
	}
	return false
}

// retryCall wraps an API call function with exponential backoff retry.
func retryCall[T any](fn func() (T, error)) (T, error) {
	var lastErr error
	var zero T
	for attempt := 0; attempt < maxRetries; attempt++ {
		result, err := fn()
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !isRetryable(err) {
			return zero, err
		}
		delay := time.Duration(retryBaseMs*(1<<attempt)) * time.Millisecond
		log.Printf("openrouter: attempt %d/%d failed (%v), retrying in %v", attempt+1, maxRetries, err, delay)
		time.Sleep(delay)
	}
	return zero, fmt.Errorf("failed after %d retries: %w", maxRetries, lastErr)
}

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

// reasoningLowModels are model ID prefixes that should get reasoning.effort:"low"
// to prevent the model from spending all output tokens on chain-of-thought.
var reasoningLowModels = []string{"deepseek/"}

func (t *openRouterTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.apiKey)
	req.Header.Set("HTTP-Referer", "https://warroom.local")
	req.Header.Set("X-Title", "War Room Debate")

	// Inject reasoning config for DeepSeek models to prevent thinking-token exhaustion.
	if req.Body != nil && req.Method == http.MethodPost && strings.Contains(req.URL.Path, "/chat/completions") {
		body, err := io.ReadAll(req.Body)
		if closeErr := req.Body.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			var payload map[string]any
			if json.Unmarshal(body, &payload) == nil {
				if model, ok := payload["model"].(string); ok {
					for _, prefix := range reasoningLowModels {
						if strings.HasPrefix(model, prefix) {
							if _, hasReasoning := payload["reasoning"]; !hasReasoning {
								payload["reasoning"] = map[string]any{"effort": "medium"}
								body, _ = json.Marshal(payload)
							}
							break
						}
					}
				}
			}
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}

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
	modelSpec, err := config.ModelByKey(modelKey)
	if err != nil {
		return "", 0, 0, err
	}
	modelID := modelSpec.ID
	if maxTokens <= 0 {
		maxTokens = 16000
	}

	req := openai.ChatCompletionRequest{
		Model:     modelID,
		Messages:  messagesToOpenAI(messages),
		MaxTokens: maxTokens,
	}

	type callResult struct {
		resp openai.ChatCompletionResponse
	}
	result, err := retryCall(func() (callResult, error) {
		r, e := client.CreateChatCompletion(context.Background(), req)
		return callResult{r}, e
	})
	if err != nil {
		return "", 0, 0, err
	}
	resp := result.resp
	if len(resp.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("no choices in response")
	}
	content = resp.Choices[0].Message.Content
	promptTokens = resp.Usage.PromptTokens
	completionTokens = resp.Usage.CompletionTokens
	return content, promptTokens, completionTokens, nil
}
