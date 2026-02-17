package openrouter

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/iota-uz/warroom/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

const maxToolIterations = 3
const maxToolCallsPerResponse = 3

// ToolExecutor runs a tool and returns the result string.
type ToolExecutor interface {
	ExecuteTool(name string, args map[string]interface{}, sourceModel string, round int) (string, error)
}

// ExtraToolProvider is optionally implemented by executors with preset-specific tools.
type ExtraToolProvider interface {
	ExtraTools() []openai.Tool
}

// CallWithTools runs the model with optional tools; loops until no tool_calls or max iterations.
func CallWithTools(
	modelKey string,
	messages []Message,
	maxTokens int,
	roundN int,
	exec ToolExecutor,
	useTools bool,
	costTracker *CostTracker,
	recordUsage func(roundN int, modelKey string, prompt, completion int),
) (content string, reasoning string, err error) {
	client, err := openRouterClient()
	if err != nil {
		return "", "", err
	}
	modelSpec, err := config.ModelByKey(modelKey)
	if err != nil {
		return "", "", err
	}
	modelID := modelSpec.ID
	maxTokens = normalizedMaxTokens(modelID, maxTokens, 16000)

	msgs := messagesToOpenAI(messages)
	// Some bridge paths request tool-capable calls but don't provide a tool executor.
	// In that case we must disable tool execution to avoid nil dereference.
	if useTools && exec == nil {
		useTools = false
	}
	if useTools && modelToolsUnsupported(modelID) {
		useTools = false
	}
	nativeSearch, err := config.HasNativeSearchByID(modelID)
	if err != nil {
		return "", "", err
	}
	tools := DebateTools
	if nativeSearch {
		tools = DebateToolsNoSearch
	}
	if provider, ok := exec.(ExtraToolProvider); ok {
		if extra := provider.ExtraTools(); len(extra) > 0 {
			combined := make([]openai.Tool, len(tools), len(tools)+len(extra))
			copy(combined, tools)
			tools = append(combined, extra...)
		}
	}

	for iter := 0; iter <= maxToolIterations; iter++ {
		req := openai.ChatCompletionRequest{
			Model:     modelID,
			Messages:  msgs,
			MaxTokens: maxTokens,
		}
		if useTools && iter < maxToolIterations {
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
			if useTools && isBadRequest400(err) {
				// Some models reject tool-calling requests on OpenRouter. Fall back to plain completion.
				markModelToolsUnsupported(modelID)
				useTools = false
				continue
			}
			return "", "", err
		}
		resp := result.resp
		if len(resp.Choices) == 0 {
			return "", "", fmt.Errorf("no choices in response")
		}

		choice := resp.Choices[0]
		msg := choice.Message
		pt := resp.Usage.PromptTokens
		ct := resp.Usage.CompletionTokens
		if costTracker != nil {
			costTracker.Record(pt, ct)
		}
		if recordUsage != nil {
			recordUsage(roundN, modelKey, pt, ct)
		}

		toolCalls := msg.ToolCalls
		if len(toolCalls) == 0 || !useTools || iter >= maxToolIterations {
			content = msg.Content
			if msg.ReasoningContent != "" {
				reasoning = msg.ReasoningContent
			}
			return content, reasoning, nil
		}

		if len(toolCalls) > maxToolCallsPerResponse {
			toolCalls = toolCalls[:maxToolCallsPerResponse]
		}

		// Append assistant message
		assistantMsg := openai.ChatCompletionMessage{
			Role:      openai.ChatMessageRoleAssistant,
			Content:   msg.Content,
			ToolCalls: toolCalls,
		}
		msgs = append(msgs, assistantMsg)

		// Execute each tool and append result
		for _, tc := range toolCalls {
			var args map[string]interface{}
			if tc.Function.Arguments != "" {
				_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			}
			if args == nil {
				args = make(map[string]interface{})
			}
			result, execErr := exec.ExecuteTool(tc.Function.Name, args, modelKey, roundN)
			if execErr != nil {
				result = "Error: " + execErr.Error()
			}
			msgs = append(msgs, openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				Content:    result,
				ToolCallID: tc.ID,
			})
		}
	}

	return "", "", fmt.Errorf("max tool iterations reached")
}

// VoteSchema is the JSON schema for R5 vote (used with response_format).
var VoteSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"vote":                map[string]interface{}{"type": "string", "enum": []string{"YES", "NO"}},
		"confidence":          map[string]interface{}{"type": "integer", "description": "0-100"},
		"reasoning":           map[string]interface{}{"type": "string"},
		"top_concern":         map[string]interface{}{"type": "string"},
		"roi_range":           map[string]interface{}{"type": "string"},
		"message_to_operator": map[string]interface{}{"type": "string"},
	},
	"required":             []string{"vote", "confidence", "reasoning", "top_concern", "roi_range", "message_to_operator"},
	"additionalProperties": false,
}

// jsonSchemaMarshaler adapts map[string]interface{} for ChatCompletionResponseFormatJSONSchema.Schema (json.Marshaler).
type jsonSchemaMarshaler map[string]interface{}

func (m jsonSchemaMarshaler) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}(m))
}

// CallWithResponseFormat calls the model with response_format (e.g. JSON schema for R5 vote).
func CallWithResponseFormat(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (content string, promptTokens, completionTokens int, err error) {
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
		maxTokens = 4000
	}

	msgs := messagesToOpenAI(messages)

	schema := VoteSchema
	if responseFormat != nil {
		if m, ok := responseFormat.(map[string]interface{}); ok {
			schema = m
		}
	}
	respFormat := &openai.ChatCompletionResponseFormat{
		Type: openai.ChatCompletionResponseFormatTypeJSONSchema,
		JSONSchema: &openai.ChatCompletionResponseFormatJSONSchema{
			Name:   "vote",
			Strict: true,
			Schema: jsonSchemaMarshaler(schema),
		},
	}

	req := openai.ChatCompletionRequest{
		Model:          modelID,
		Messages:       msgs,
		MaxTokens:      maxTokens,
		ResponseFormat: respFormat,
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
		return "", 0, 0, fmt.Errorf("no choices")
	}
	return resp.Choices[0].Message.Content,
		resp.Usage.PromptTokens,
		resp.Usage.CompletionTokens,
		nil
}
