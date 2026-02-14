package openrouter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/iota-uz/warroom/internal/config"
	openai "github.com/sashabaranov/go-openai"
)

// StreamEventType identifies what kind of streaming event occurred.
type StreamEventType int

const (
	// StreamContentChunk is a partial content delta from the model.
	StreamContentChunk StreamEventType = iota
	// StreamToolStart is sent when a tool execution begins.
	StreamToolStart
)

// StreamEvent carries a single streaming event for the TUI preview.
type StreamEvent struct {
	ModelKey string
	Type     StreamEventType
	Content  string // chunk text for ContentChunk, tool name for ToolStart
}

// streamThrottleChars controls how many new chars accumulate before sending a preview event.
const streamThrottleChars = 50

// CallWithToolsStreaming mirrors CallWithTools but streams partial content on eventCh.
// The caller must close eventCh after this function returns.
// Falls back to non-streaming api.CallWithTools on first-iteration stream errors.
// The api parameter is used for fallback; streaming uses the raw go-openai client
// because the go-openai library's streaming API is not abstracted behind an interface.
func CallWithToolsStreaming(
	api OpenRouterAPI,
	modelKey string,
	messages []Message,
	maxTokens int,
	roundN int,
	exec ToolExecutor,
	useTools bool,
	costTracker *CostTracker,
	recordUsage func(roundN int, modelKey string, prompt, completion int),
	eventCh chan<- StreamEvent,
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
	if maxTokens <= 0 {
		if n, e := config.MaxOutputByID(modelID); e == nil {
			maxTokens = n
		} else {
			maxTokens = 16000
		}
	}

	msgs := messagesToOpenAI(messages)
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
			Stream:    true,
			StreamOptions: &openai.StreamOptions{
				IncludeUsage: true,
			},
		}
		if useTools && iter < maxToolIterations {
			req.Tools = tools
			req.ToolChoice = "auto"
		}

		streamContent, streamReasoning, toolCalls, pt, ct, streamErr := streamOneCall(client, req, modelKey, eventCh)
		if streamErr != nil {
			if iter == 0 {
				// First iteration: safe to fallback to non-streaming (no side effects yet).
				return api.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
			}
			// Mid-loop failure: cannot safely replay (tools already executed). Propagate error.
			return "", "", streamErr
		}

		if costTracker != nil {
			costTracker.Record(pt, ct)
		}
		if recordUsage != nil {
			recordUsage(roundN, modelKey, pt, ct)
		}

		if len(toolCalls) == 0 || !useTools || iter >= maxToolIterations {
			return streamContent, streamReasoning, nil
		}

		if len(toolCalls) > maxToolCallsPerResponse {
			toolCalls = toolCalls[:maxToolCallsPerResponse]
		}

		// Append assistant message with tool calls.
		assistantMsg := openai.ChatCompletionMessage{
			Role:      openai.ChatMessageRoleAssistant,
			Content:   streamContent,
			ToolCalls: toolCalls,
		}
		msgs = append(msgs, assistantMsg)

		// Execute tools and append results.
		for _, tc := range toolCalls {
			// Send tool start event.
			eventCh <- StreamEvent{ModelKey: modelKey, Type: StreamToolStart, Content: tc.Function.Name}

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

// streamOneCall streams a single chat completion and returns accumulated results.
func streamOneCall(
	client *openai.Client,
	req openai.ChatCompletionRequest,
	modelKey string,
	eventCh chan<- StreamEvent,
) (content, reasoning string, toolCalls []openai.ToolCall, promptTokens, completionTokens int, err error) {
	stream, err := client.CreateChatCompletionStream(context.Background(), req)
	if err != nil {
		return "", "", nil, 0, 0, err
	}
	defer func() { _ = stream.Close() }()

	var contentBuf string
	var reasoningBuf string
	toolCallMap := make(map[int]*openai.ToolCall) // index → accumulated tool call
	lastSentLen := 0                              // content length at last event send

	for {
		chunk, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return "", "", nil, 0, 0, recvErr
		}

		// Token usage comes on the final chunk.
		if chunk.Usage != nil {
			promptTokens = chunk.Usage.PromptTokens
			completionTokens = chunk.Usage.CompletionTokens
		}

		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta

		// Content delta.
		if delta.Content != "" {
			contentBuf += delta.Content
			// Throttled preview event.
			if len(contentBuf)-lastSentLen >= streamThrottleChars {
				eventCh <- StreamEvent{
					ModelKey: modelKey,
					Type:     StreamContentChunk,
					Content:  contentBuf,
				}
				lastSentLen = len(contentBuf)
			}
		}

		// Reasoning delta (for models that support it).
		if delta.ReasoningContent != "" {
			reasoningBuf += delta.ReasoningContent
		}

		// Tool call deltas — accumulate by index.
		for _, tcDelta := range delta.ToolCalls {
			idx := 0
			if tcDelta.Index != nil {
				idx = *tcDelta.Index
			}
			existing, ok := toolCallMap[idx]
			if !ok {
				tc := openai.ToolCall{
					Index: tcDelta.Index,
					ID:    tcDelta.ID,
					Type:  tcDelta.Type,
					Function: openai.FunctionCall{
						Name:      tcDelta.Function.Name,
						Arguments: tcDelta.Function.Arguments,
					},
				}
				toolCallMap[idx] = &tc
			} else {
				if tcDelta.ID != "" {
					existing.ID = tcDelta.ID
				}
				if tcDelta.Function.Name != "" {
					existing.Function.Name += tcDelta.Function.Name
				}
				if tcDelta.Function.Arguments != "" {
					existing.Function.Arguments += tcDelta.Function.Arguments
				}
			}
		}
	}

	// Send final content if there's unsent content.
	if len(contentBuf) > lastSentLen {
		eventCh <- StreamEvent{
			ModelKey: modelKey,
			Type:     StreamContentChunk,
			Content:  contentBuf,
		}
	}

	// Collect tool calls in order by finding the max index.
	var result []openai.ToolCall
	maxIdx := -1
	for idx := range toolCallMap {
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	for i := 0; i <= maxIdx; i++ {
		if tc, ok := toolCallMap[i]; ok {
			result = append(result, *tc)
		}
	}

	return contentBuf, reasoningBuf, result, promptTokens, completionTokens, nil
}

// CallDiscoveryStepStreaming mirrors CallDiscoveryStep but streams partial content on eventCh.
// The caller must close eventCh after this function returns.
// Falls back to non-streaming CallDiscoveryStep on error.
func CallDiscoveryStepStreaming(
	messages []DiscoveryMessage,
	tools []openai.Tool,
	maxTokens int,
	eventCh chan<- StreamEvent,
) (content string, toolCalls []openai.ToolCall, promptTokens, completionTokens int, err error) {
	client, clientErr := openRouterClient()
	if clientErr != nil {
		// Fallback to non-streaming.
		return CallDiscoveryStep(messages, tools, maxTokens)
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
		Stream:    true,
		StreamOptions: &openai.StreamOptions{
			IncludeUsage: true,
		},
	}
	if len(tools) > 0 {
		req.Tools = tools
		req.ToolChoice = "auto"
	}

	streamContent, _, tcs, pt, ct, streamErr := streamOneCall(client, req, "opus", eventCh)
	if streamErr != nil {
		// Fallback to non-streaming on stream error.
		return CallDiscoveryStep(messages, tools, maxTokens)
	}

	return streamContent, tcs, pt, ct, nil
}
