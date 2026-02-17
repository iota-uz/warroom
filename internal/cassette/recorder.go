package cassette

import (
	"sync"
	"time"

	openai "github.com/sashabaranov/go-openai"

	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/sim"
)

// RecordingAPI wraps an OpenRouterAPI and appends each response to a JSONL cassette file.
// Each entry is flushed immediately (crash-safe). The caller must call WriteTrailer
// after the session ends to record the final topic.
type RecordingAPI struct {
	inner openrouter.OpenRouterAPI
	fs    sim.FS
	path  string
	mu    sync.Mutex
}

// NewRecordingAPI creates a RecordingAPI that wraps inner and writes to path.
// It writes the cassette header immediately.
func NewRecordingAPI(inner openrouter.OpenRouterAPI, fs sim.FS, path string, topic string, cheapMode bool, clock sim.Clock) (*RecordingAPI, error) {
	r := &RecordingAPI{
		inner: inner,
		fs:    fs,
		path:  path,
	}
	header := Header{
		Type:      TypeHeader,
		Version:   Version,
		Topic:     topic,
		Timestamp: clock.Now().Format(time.RFC3339),
		CheapMode: cheapMode,
	}
	if err := appendLine(fs, path, header); err != nil {
		return nil, err
	}
	return r, nil
}

// WriteTrailer appends the trailer with the final (post-discovery) topic.
func (r *RecordingAPI) WriteTrailer(finalTopic string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return appendLine(r.fs, r.path, Trailer{
		Type:       TypeTrailer,
		FinalTopic: finalTopic,
	})
}

// Call delegates to the inner API and records the result.
func (r *RecordingAPI) Call(modelKey string, messages []openrouter.Message, maxTokens int) (string, int, int, error) {
	content, pt, ct, err := r.inner.Call(modelKey, messages, maxTokens)
	r.record(Entry{
		Type:     TypeCall,
		ModelKey: modelKey,
		Content:  content,
		Prompt:   pt,
		Complete: ct,
		Error:    errString(err),
	})
	return content, pt, ct, err
}

// CallWithResponseFormat delegates to the inner API and records the result.
func (r *RecordingAPI) CallWithResponseFormat(modelKey string, messages []openrouter.Message, maxTokens int, responseFormat interface{}) (string, int, int, error) {
	content, pt, ct, err := r.inner.CallWithResponseFormat(modelKey, messages, maxTokens, responseFormat)
	r.record(Entry{
		Type:     TypeCall,
		ModelKey: modelKey,
		Content:  content,
		Prompt:   pt,
		Complete: ct,
		Error:    errString(err),
	})
	return content, pt, ct, err
}

// CallDiscoveryStep delegates to the inner API and records the result.
func (r *RecordingAPI) CallDiscoveryStep(messages []openrouter.DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	content, toolCalls, pt, ct, err := r.inner.CallDiscoveryStep(messages, tools, maxTokens)
	r.record(Entry{
		Type:      TypeCallDiscovery,
		Content:   content,
		ToolCalls: toolCalls,
		Prompt:    pt,
		Complete:  ct,
		Error:     errString(err),
	})
	return content, toolCalls, pt, ct, err
}

// CallWithTools delegates to the inner API and records the final result.
func (r *RecordingAPI) CallWithTools(
	modelKey string,
	messages []openrouter.Message,
	maxTokens int,
	roundN int,
	exec openrouter.ToolExecutor,
	useTools bool,
	costTracker *openrouter.CostTracker,
	recordUsage func(roundN int, modelKey string, prompt, completion int),
) (string, string, error) {
	content, reasoning, err := r.inner.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	r.record(Entry{
		Type:      TypeCallWithTools,
		ModelKey:  modelKey,
		Content:   content,
		Reasoning: reasoning,
		Error:     errString(err),
		// Note: prompt/complete tokens for CallWithTools are recorded by the
		// recordUsage callback in the inner API, not captured here at the
		// interface level. We store 0 since the callback already handled it.
	})
	return content, reasoning, err
}

func (r *RecordingAPI) record(entry Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Best-effort write — cassette is not critical path.
	_ = appendLine(r.fs, r.path, entry)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
