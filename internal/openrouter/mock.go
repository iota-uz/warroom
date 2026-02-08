package openrouter

import (
	"fmt"
	"sync"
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
