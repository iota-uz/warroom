// Package cassette provides recording and playback of OpenRouter API responses
// for TUI testing with real LLM data.
//
// A cassette is a JSONL file: line 1 is a Header, subsequent lines are Entries
// (one per API call), and an optional Trailer at the end with the final topic.
package cassette

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	openai "github.com/sashabaranov/go-openai"

	"github.com/iota-uz/warroom2/internal/sim"
)

// Format version — bump if the schema changes incompatibly.
const Version = 1

// Entry types for the JSONL format.
const (
	TypeHeader         = "header"
	TypeCall           = "call"
	TypeCallDiscovery  = "call_discovery"
	TypeCallWithTools  = "call_with_tools"
	TypeTrailer        = "trailer"
)

// Header is the first line of a cassette file.
type Header struct {
	Type      string `json:"type"`       // always "header"
	Version   int    `json:"version"`    // cassette format version
	Topic     string `json:"topic"`      // initial topic (before discovery)
	Timestamp string `json:"timestamp"`  // RFC3339
	CheapMode bool   `json:"cheap_mode"` // whether cheap mode was active
}

// Entry represents a single recorded API response.
type Entry struct {
	Type      string           `json:"type"`                // "call", "call_discovery", "call_with_tools"
	ModelKey  string           `json:"model_key,omitempty"` // model key (empty for discovery)
	Content   string           `json:"content"`             // response text
	Reasoning string           `json:"reasoning,omitempty"` // extended thinking (CallWithTools only)
	ToolCalls []openai.ToolCall `json:"tool_calls,omitempty"` // tool calls (discovery only)
	Prompt    int              `json:"prompt"`              // prompt tokens
	Complete  int              `json:"complete"`            // completion tokens
	Error     string           `json:"error,omitempty"`     // serialized error, empty if nil
}

// Trailer is the last line of a cassette file, written when the session ends.
type Trailer struct {
	Type       string `json:"type"`        // always "trailer"
	FinalTopic string `json:"final_topic"` // topic after discovery
}

// Cassette holds the parsed contents of a cassette file.
type Cassette struct {
	Header  Header
	Entries []Entry
	Trailer *Trailer // nil if no trailer (e.g. crash during recording)
}

// FinalTopic returns the post-discovery topic. Falls back to header topic
// if the trailer is missing (incomplete cassette from a crash).
func (c *Cassette) FinalTopic() string {
	if c.Trailer != nil && c.Trailer.FinalTopic != "" {
		return c.Trailer.FinalTopic
	}
	return c.Header.Topic
}

// Load reads a cassette JSONL file and returns a parsed Cassette.
func Load(fs sim.FS, path string) (*Cassette, error) {
	data, err := fs.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cassette: read %s: %w", path, err)
	}
	return Parse(data)
}

// Parse parses cassette JSONL data from raw bytes.
func Parse(data []byte) (*Cassette, error) {
	c := &Cassette{}
	scanner := bufio.NewScanner(io.Reader(newBytesReader(data)))
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024) // up to 10MB lines

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// Peek at the type field to decide how to unmarshal.
		var peek struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(line, &peek); err != nil {
			return nil, fmt.Errorf("cassette: line %d: %w", lineNum, err)
		}

		switch peek.Type {
		case TypeHeader:
			if err := json.Unmarshal(line, &c.Header); err != nil {
				return nil, fmt.Errorf("cassette: header (line %d): %w", lineNum, err)
			}
			if c.Header.Version > Version {
				return nil, fmt.Errorf("cassette: unsupported version %d (max %d)", c.Header.Version, Version)
			}
		case TypeTrailer:
			var t Trailer
			if err := json.Unmarshal(line, &t); err != nil {
				return nil, fmt.Errorf("cassette: trailer (line %d): %w", lineNum, err)
			}
			c.Trailer = &t
		case TypeCall, TypeCallDiscovery, TypeCallWithTools:
			var e Entry
			if err := json.Unmarshal(line, &e); err != nil {
				return nil, fmt.Errorf("cassette: entry (line %d): %w", lineNum, err)
			}
			c.Entries = append(c.Entries, e)
		default:
			return nil, fmt.Errorf("cassette: unknown type %q (line %d)", peek.Type, lineNum)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("cassette: scan: %w", err)
	}
	if c.Header.Type == "" {
		return nil, fmt.Errorf("cassette: missing header")
	}
	return c, nil
}

// appendLine marshals v as JSON and appends it (plus newline) to the file.
func appendLine(fs sim.FS, path string, v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("cassette: marshal: %w", err)
	}
	data = append(data, '\n')
	return fs.AppendFile(path, data, 0644)
}

// bytesReader wraps []byte to satisfy io.Reader for bufio.Scanner.
type bytesReader struct {
	data []byte
	pos  int
}

func newBytesReader(data []byte) *bytesReader {
	return &bytesReader{data: data}
}

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
