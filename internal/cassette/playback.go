package cassette

import (
	"fmt"
	"sync"

	openai "github.com/sashabaranov/go-openai"

	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/sim"
)

// PlaybackAPI implements OpenRouterAPI by replaying entries from a cassette.
// It uses per-model-key FIFO queues (same pattern as ScriptedAPI).
type PlaybackAPI struct {
	mu             sync.Mutex
	header         Header
	trailer        *Trailer
	callQueues     map[string][]Entry // model_key → FIFO for Call entries
	toolQueues     map[string][]Entry // model_key → FIFO for CallWithTools entries
	discoveryQueue []Entry            // FIFO for CallDiscoveryStep entries
	hasDiscovery   bool               // set on load, not affected by consumption
}

// LoadPlayback reads a cassette file and returns a PlaybackAPI ready to serve.
func LoadPlayback(fs sim.FS, path string) (*PlaybackAPI, error) {
	c, err := Load(fs, path)
	if err != nil {
		return nil, err
	}
	return NewPlaybackFromCassette(c), nil
}

// NewPlaybackFromCassette creates a PlaybackAPI from an already-parsed Cassette.
func NewPlaybackFromCassette(c *Cassette) *PlaybackAPI {
	p := &PlaybackAPI{
		header:     c.Header,
		trailer:    c.Trailer,
		callQueues: make(map[string][]Entry),
		toolQueues: make(map[string][]Entry),
	}
	for _, e := range c.Entries {
		switch e.Type {
		case TypeCall:
			p.callQueues[e.ModelKey] = append(p.callQueues[e.ModelKey], e)
		case TypeCallWithTools:
			p.toolQueues[e.ModelKey] = append(p.toolQueues[e.ModelKey], e)
		case TypeCallDiscovery:
			p.discoveryQueue = append(p.discoveryQueue, e)
			p.hasDiscovery = true
		}
	}
	return p
}

// Header returns the cassette header metadata.
func (p *PlaybackAPI) Header() Header {
	return p.header
}

// FinalTopic returns the post-discovery topic.
func (p *PlaybackAPI) FinalTopic() string {
	if p.trailer != nil && p.trailer.FinalTopic != "" {
		return p.trailer.FinalTopic
	}
	return p.header.Topic
}

// HasDiscovery returns true if the cassette contains discovery entries.
func (p *PlaybackAPI) HasDiscovery() bool {
	return p.hasDiscovery
}

// Call pops the next Call entry for the given model key.
func (p *PlaybackAPI) Call(modelKey string, _ []openrouter.Message, _ int) (string, int, int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	queue := p.callQueues[modelKey]
	if len(queue) == 0 {
		return "", 0, 0, fmt.Errorf("cassette: no more Call entries for model %q", modelKey)
	}
	entry := queue[0]
	p.callQueues[modelKey] = queue[1:]

	if entry.Error != "" {
		return "", 0, 0, fmt.Errorf("cassette (recorded): %s", entry.Error)
	}
	return entry.Content, entry.Prompt, entry.Complete, nil
}

// CallWithResponseFormat pops the next Call entry (same as Call, ignores response format).
func (p *PlaybackAPI) CallWithResponseFormat(modelKey string, messages []openrouter.Message, maxTokens int, _ interface{}) (string, int, int, error) {
	return p.Call(modelKey, messages, maxTokens)
}

// CallDiscoveryStep pops the next discovery entry.
func (p *PlaybackAPI) CallDiscoveryStep(_ []openrouter.DiscoveryMessage, _ []openai.Tool, _ int) (string, []openai.ToolCall, int, int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.discoveryQueue) == 0 {
		return "", nil, 0, 0, fmt.Errorf("cassette: no more CallDiscoveryStep entries")
	}
	entry := p.discoveryQueue[0]
	p.discoveryQueue = p.discoveryQueue[1:]

	if entry.Error != "" {
		return "", nil, 0, 0, fmt.Errorf("cassette (recorded): %s", entry.Error)
	}
	return entry.Content, entry.ToolCalls, entry.Prompt, entry.Complete, nil
}

// CallWithTools pops the next CallWithTools entry for the given model key.
// It calls recordUsage with the recorded token counts but does NOT call the ToolExecutor.
func (p *PlaybackAPI) CallWithTools(
	modelKey string,
	_ []openrouter.Message,
	_ int,
	roundN int,
	_ openrouter.ToolExecutor,
	_ bool,
	_ *openrouter.CostTracker,
	recordUsage func(roundN int, modelKey string, prompt, completion int),
) (string, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	queue := p.toolQueues[modelKey]
	if len(queue) == 0 {
		return "", "", fmt.Errorf("cassette: no more CallWithTools entries for model %q", modelKey)
	}
	entry := queue[0]
	p.toolQueues[modelKey] = queue[1:]

	if recordUsage != nil && (entry.Prompt > 0 || entry.Complete > 0) {
		recordUsage(roundN, modelKey, entry.Prompt, entry.Complete)
	}

	if entry.Error != "" {
		return "", "", fmt.Errorf("cassette (recorded): %s", entry.Error)
	}
	return entry.Content, entry.Reasoning, nil
}
