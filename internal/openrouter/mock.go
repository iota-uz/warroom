package openrouter

import (
	"fmt"
	"sync"

	openai "github.com/sashabaranov/go-openai"
)

// MockResponse is a single stubbed response for MockCaller.
type MockResponse struct {
	Content   string
	Prompt    int
	Complete  int
	Err       error
}

// CallRecord holds one recorded Call invocation for assertions.
type CallRecord struct {
	ModelKey   string
	Messages   []Message
	MaxTokens  int
}

// MockCaller implements ChatCaller with configurable responses and call recording.
// Safe for concurrent use. Use in tests only; no real API calls.
type MockCaller struct {
	mu        sync.Mutex
	responses []MockResponse
	records   []CallRecord
	callFn    func(modelKey string, messages []Message, maxTokens int) (string, int, int, error)
}

// NewMockCaller returns a MockCaller with no responses (returns zero values and nil error when exhausted).
func NewMockCaller() *MockCaller {
	return &MockCaller{}
}

// WithResponses sets the response queue. Each Call consumes the next response; when exhausted, returns "", 0, 0, nil.
func (m *MockCaller) WithResponses(rs []MockResponse) *MockCaller {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.responses = make([]MockResponse, len(rs))
	copy(m.responses, rs)
	return m
}

// WithFunc sets a custom function for all calls (overrides response queue).
func (m *MockCaller) WithFunc(fn func(modelKey string, messages []Message, maxTokens int) (string, int, int, error)) *MockCaller {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.callFn = fn
	return m
}

// Call implements ChatCaller. Records the invocation, then returns the next stub or callFn result.
func (m *MockCaller) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	m.mu.Lock()
	// Snapshot messages for recording (caller may reuse the slice)
	msgCopy := make([]Message, len(messages))
	copy(msgCopy, messages)
	m.records = append(m.records, CallRecord{ModelKey: modelKey, Messages: msgCopy, MaxTokens: maxTokens})
	if m.callFn != nil {
		fn := m.callFn
		m.mu.Unlock()
		return fn(modelKey, messages, maxTokens)
	}
	if len(m.responses) == 0 {
		m.mu.Unlock()
		return "", 0, 0, nil
	}
	r := m.responses[0]
	m.responses = m.responses[1:]
	m.mu.Unlock()
	return r.Content, r.Prompt, r.Complete, r.Err
}

// Records returns a copy of all Call invocations for assertions.
func (m *MockCaller) Records() []CallRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]CallRecord, len(m.records))
	for i := range m.records {
		out[i] = CallRecord{
			ModelKey:  m.records[i].ModelKey,
			Messages:  append([]Message(nil), m.records[i].Messages...),
			MaxTokens: m.records[i].MaxTokens,
		}
	}
	return out
}

// LastUserContent returns the content of the last user message in the most recent recorded call, or "".
func (m *MockCaller) LastUserContent() string {
	recs := m.Records()
	if len(recs) == 0 {
		return ""
	}
	msgs := recs[len(recs)-1].Messages
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Content
		}
	}
	return ""
}

// Reset clears recorded calls and leaves responses/callFn unchanged.
func (m *MockCaller) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = nil
}

// AssertNumCalls is a test helper that returns an error if the number of recorded calls is not n.
func (m *MockCaller) AssertNumCalls(n int) error {
	recs := m.Records()
	if len(recs) != n {
		return fmt.Errorf("mock caller: expected %d calls, got %d", n, len(recs))
	}
	return nil
}

// MockOpenRouterAPI implements OpenRouterAPI with configurable stubs for tests.
// No real API calls. Set CallFn, CallDiscoveryStepFn, CallWithToolsFn to override defaults.
type MockOpenRouterAPI struct {
	CallFn                     func(modelKey string, messages []Message, maxTokens int) (string, int, int, error)
	CallWithResponseFormatFn   func(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (string, int, int, error)
	CallDiscoveryStepFn        func(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error)
	CallWithToolsFn            func(modelKey string, messages []Message, maxTokens int, roundN int, exec ToolExecutor, useTools bool, costTracker *CostTracker, recordUsage func(roundN int, modelKey string, prompt, completion int)) (string, string, error)
}

// Call implements OpenRouterAPI.
func (m *MockOpenRouterAPI) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	if m.CallFn != nil {
		return m.CallFn(modelKey, messages, maxTokens)
	}
	return "", 0, 0, nil
}

// CallWithResponseFormat implements OpenRouterAPI.
func (m *MockOpenRouterAPI) CallWithResponseFormat(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (string, int, int, error) {
	if m.CallWithResponseFormatFn != nil {
		return m.CallWithResponseFormatFn(modelKey, messages, maxTokens, responseFormat)
	}
	// Fall back to regular Call (ignore response format).
	return m.Call(modelKey, messages, maxTokens)
}

// CallDiscoveryStep implements OpenRouterAPI.
func (m *MockOpenRouterAPI) CallDiscoveryStep(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	if m.CallDiscoveryStepFn != nil {
		return m.CallDiscoveryStepFn(messages, tools, maxTokens)
	}
	return "", nil, 0, 0, nil
}

// CallWithTools implements OpenRouterAPI.
func (m *MockOpenRouterAPI) CallWithTools(modelKey string, messages []Message, maxTokens int, roundN int, exec ToolExecutor, useTools bool, costTracker *CostTracker, recordUsage func(roundN int, modelKey string, prompt, completion int)) (string, string, error) {
	if m.CallWithToolsFn != nil {
		return m.CallWithToolsFn(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	}
	return "", "", nil
}

// MockOpenRouterAPIWithCaller returns an OpenRouterAPI that uses the given MockCaller for Call
// and returns empty/nil for CallDiscoveryStep and CallWithTools. Useful for TUI tests.
func MockOpenRouterAPIWithCaller(caller *MockCaller) OpenRouterAPI {
	return &MockOpenRouterAPI{
		CallFn: caller.Call,
	}
}
