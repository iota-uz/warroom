package openrouter

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"

	openai "github.com/sashabaranov/go-openai"
)

// CachingAPI wraps an OpenRouterAPI with content-addressable file-based caching.
// Cache entries are stored as individual JSON files keyed by SHA256 hash.
// Thread-safe via atomic writes (temp file + rename).
type CachingAPI struct {
	inner OpenRouterAPI
	dir   string
	hits  atomic.Int64
	misses atomic.Int64
}

// CacheStats reports cache hit/miss counts.
type CacheStats struct {
	Hits   int64
	Misses int64
}

// cachedCallResponse is the stored format for Call responses.
type cachedCallResponse struct {
	Content          string `json:"content"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
}

// cachedCallWithToolsResponse is the stored format for CallWithTools responses.
type cachedCallWithToolsResponse struct {
	Content   string `json:"content"`
	Reasoning string `json:"reasoning"`
}

// cachedDiscoveryResponse is the stored format for CallDiscoveryStep responses.
type cachedDiscoveryResponse struct {
	Content          string           `json:"content"`
	ToolCalls        []openai.ToolCall `json:"tool_calls,omitempty"`
	PromptTokens     int              `json:"prompt_tokens"`
	CompletionTokens int              `json:"completion_tokens"`
}

// NewCachingAPI creates a CachingAPI that caches to the given directory.
// The directory is created if it does not exist.
func NewCachingAPI(inner OpenRouterAPI, cacheDir string) (*CachingAPI, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	return &CachingAPI{inner: inner, dir: cacheDir}, nil
}

// Stats returns current hit/miss counts.
func (c *CachingAPI) Stats() CacheStats {
	return CacheStats{
		Hits:   c.hits.Load(),
		Misses: c.misses.Load(),
	}
}

// Clear removes all cache entries.
func (c *CachingAPI) Clear() error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			if err := os.Remove(filepath.Join(c.dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// Call implements OpenRouterAPI with caching.
func (c *CachingAPI) Call(modelKey string, messages []Message, maxTokens int) (string, int, int, error) {
	key := c.cacheKey("call", modelKey, messages, maxTokens, nil)
	if cached, err := c.readCache(key); err == nil {
		var resp cachedCallResponse
		if json.Unmarshal(cached, &resp) == nil {
			c.hits.Add(1)
			return resp.Content, resp.PromptTokens, resp.CompletionTokens, nil
		}
	}

	c.misses.Add(1)
	content, pt, ct, err := c.inner.Call(modelKey, messages, maxTokens)
	if err != nil {
		return content, pt, ct, err
	}

	resp := cachedCallResponse{Content: content, PromptTokens: pt, CompletionTokens: ct}
	if data, jerr := json.Marshal(resp); jerr == nil {
		_ = c.writeCache(key, data)
	}
	return content, pt, ct, nil
}

// CallWithResponseFormat implements OpenRouterAPI with caching.
func (c *CachingAPI) CallWithResponseFormat(modelKey string, messages []Message, maxTokens int, responseFormat interface{}) (string, int, int, error) {
	key := c.cacheKey("callWithResponseFormat", modelKey, messages, maxTokens, map[string]interface{}{
		"responseFormat": responseFormat,
	})
	if cached, err := c.readCache(key); err == nil {
		var resp cachedCallResponse
		if json.Unmarshal(cached, &resp) == nil {
			c.hits.Add(1)
			return resp.Content, resp.PromptTokens, resp.CompletionTokens, nil
		}
	}

	c.misses.Add(1)
	content, pt, ct, err := c.inner.CallWithResponseFormat(modelKey, messages, maxTokens, responseFormat)
	if err != nil {
		return content, pt, ct, err
	}

	resp := cachedCallResponse{Content: content, PromptTokens: pt, CompletionTokens: ct}
	if data, jerr := json.Marshal(resp); jerr == nil {
		_ = c.writeCache(key, data)
	}
	return content, pt, ct, nil
}

// CallDiscoveryStep implements OpenRouterAPI with caching.
func (c *CachingAPI) CallDiscoveryStep(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) (string, []openai.ToolCall, int, int, error) {
	key := c.discoveryKey(messages, tools, maxTokens)
	if cached, err := c.readCache(key); err == nil {
		var resp cachedDiscoveryResponse
		if json.Unmarshal(cached, &resp) == nil {
			c.hits.Add(1)
			return resp.Content, resp.ToolCalls, resp.PromptTokens, resp.CompletionTokens, nil
		}
	}

	c.misses.Add(1)
	content, toolCalls, pt, ct, err := c.inner.CallDiscoveryStep(messages, tools, maxTokens)
	if err != nil {
		return content, toolCalls, pt, ct, err
	}

	resp := cachedDiscoveryResponse{Content: content, ToolCalls: toolCalls, PromptTokens: pt, CompletionTokens: ct}
	if data, jerr := json.Marshal(resp); jerr == nil {
		_ = c.writeCache(key, data)
	}
	return content, toolCalls, pt, ct, nil
}

// CallWithTools implements OpenRouterAPI with caching.
// Note: Tool execution is non-deterministic, so we cache the final result
// keyed by the initial request parameters.
func (c *CachingAPI) CallWithTools(modelKey string, messages []Message, maxTokens int, roundN int, exec ToolExecutor, useTools bool, costTracker *CostTracker, recordUsage func(int, string, int, int)) (string, string, error) {
	key := c.cacheKey("callWithTools", modelKey, messages, maxTokens, map[string]interface{}{
		"round":    roundN,
		"useTools": useTools,
	})
	if cached, err := c.readCache(key); err == nil {
		var resp cachedCallWithToolsResponse
		if json.Unmarshal(cached, &resp) == nil {
			c.hits.Add(1)
			return resp.Content, resp.Reasoning, nil
		}
	}

	c.misses.Add(1)
	content, reasoning, err := c.inner.CallWithTools(modelKey, messages, maxTokens, roundN, exec, useTools, costTracker, recordUsage)
	if err != nil {
		return content, reasoning, err
	}

	resp := cachedCallWithToolsResponse{Content: content, Reasoning: reasoning}
	if data, jerr := json.Marshal(resp); jerr == nil {
		_ = c.writeCache(key, data)
	}
	return content, reasoning, nil
}

// cacheKey generates a SHA256 hash from the request parameters.
func (c *CachingAPI) cacheKey(method, modelKey string, messages []Message, maxTokens int, extra map[string]interface{}) string {
	input := map[string]interface{}{
		"method":    method,
		"model":     modelKey,
		"messages":  messages,
		"maxTokens": maxTokens,
	}
	for k, v := range extra {
		input[k] = v
	}
	return hashJSON(input)
}

// discoveryKey generates a SHA256 hash for discovery requests.
func (c *CachingAPI) discoveryKey(messages []DiscoveryMessage, tools []openai.Tool, maxTokens int) string {
	input := map[string]interface{}{
		"method":    "discoveryStep",
		"messages":  messages,
		"tools":     tools,
		"maxTokens": maxTokens,
	}
	return hashJSON(input)
}

// hashJSON produces a deterministic SHA256 hex digest for the given value.
// Keys are sorted for stability.
func hashJSON(v interface{}) string {
	data, err := canonicalJSON(v)
	if err != nil {
		// Fallback: use fmt.Sprintf
		data = []byte(fmt.Sprintf("%v", v))
	}
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h)
}

// canonicalJSON marshals a value with sorted map keys for deterministic output.
func canonicalJSON(v interface{}) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	// Re-parse and re-serialize with sorted keys
	var raw interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return data, nil // fallback to original
	}
	return marshalSorted(raw)
}

func marshalSorted(v interface{}) ([]byte, error) {
	switch val := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := []byte("{")
		for i, k := range keys {
			if i > 0 {
				out = append(out, ',')
			}
			keyBytes, _ := json.Marshal(k)
			valBytes, err := marshalSorted(val[k])
			if err != nil {
				return nil, err
			}
			out = append(out, keyBytes...)
			out = append(out, ':')
			out = append(out, valBytes...)
		}
		out = append(out, '}')
		return out, nil
	case []interface{}:
		out := []byte("[")
		for i, item := range val {
			if i > 0 {
				out = append(out, ',')
			}
			itemBytes, err := marshalSorted(item)
			if err != nil {
				return nil, err
			}
			out = append(out, itemBytes...)
		}
		out = append(out, ']')
		return out, nil
	default:
		return json.Marshal(v)
	}
}

func (c *CachingAPI) cachePath(key string) string {
	return filepath.Join(c.dir, key+".json")
}

func (c *CachingAPI) readCache(key string) ([]byte, error) {
	return os.ReadFile(c.cachePath(key))
}

// writeCache atomically writes data to the cache using temp+rename.
func (c *CachingAPI) writeCache(key string, data []byte) error {
	path := c.cachePath(key)
	f, err := os.CreateTemp(c.dir, "cache-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
