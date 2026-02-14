// Package debate provides the composable core library for multi-LLM debates.
// It has zero imports to internal/* and depends only on the Go standard library.
package debate

import (
	"context"
	"encoding/json"
)

// Message is a chat message (role + content) for LLM calls.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// CallResult holds the response from a simple LLM call.
type CallResult struct {
	Content          string
	Reasoning        string
	PromptTokens     int
	CompletionTokens int
}

// ToolCall represents a single tool invocation requested by the LLM.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string // raw JSON
}

// ToolCallResult holds the response from an LLM call that may include tool calls.
type ToolCallResult struct {
	Content          string
	Reasoning        string
	ToolCalls        []ToolCall
	PromptTokens     int
	CompletionTokens int
}

// DiscoveryMessage represents a multi-turn message that can include tool calls.
// Used for the discovery phase where the conversation includes tool call/result exchanges.
type DiscoveryMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolSchema describes a tool's interface for the LLM.
type ToolSchema struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema
}

// Provider abstracts LLM API calls. Implementations include live OpenRouter,
// scripted responses (simulation), and cassette playback.
type Provider interface {
	// Call sends a simple chat completion request.
	Call(ctx context.Context, modelID string, messages []Message, maxTokens int) (CallResult, error)

	// CallWithTools sends a chat completion request with tool definitions.
	// The LLM may return tool calls instead of (or alongside) content.
	CallWithTools(ctx context.Context, modelID string, messages []Message, maxTokens int, tools []ToolSchema) (ToolCallResult, error)

	// CallDiscovery sends a discovery-phase chat completion with tool definitions.
	// Uses DiscoveryMessage to support multi-turn tool call conversations.
	CallDiscovery(ctx context.Context, modelID string, messages []DiscoveryMessage, maxTokens int, tools []ToolSchema) (ToolCallResult, error)
}

// StreamEvent carries a partial streaming event for live preview.
type StreamEvent struct {
	ModelKey string
	Type     StreamEventType
	Content  string
}

// StreamEventType identifies what kind of streaming event occurred.
type StreamEventType int

const (
	StreamContentChunk StreamEventType = iota
	StreamToolStart
)

// StreamingProvider optionally extends Provider with streaming support.
type StreamingProvider interface {
	Provider
	// CallWithToolsStreaming is like CallWithTools but sends partial events on eventCh.
	// The caller must NOT close eventCh — the implementation closes it when done.
	CallWithToolsStreaming(ctx context.Context, modelID string, messages []Message, maxTokens int, tools []ToolSchema, eventCh chan<- StreamEvent) (ToolCallResult, error)
	// CallDiscoveryStreaming is like CallDiscovery but sends partial events on eventCh.
	CallDiscoveryStreaming(ctx context.Context, modelID string, messages []DiscoveryMessage, maxTokens int, tools []ToolSchema, eventCh chan<- StreamEvent) (ToolCallResult, error)
}
