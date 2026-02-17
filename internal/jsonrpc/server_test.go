package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// safeBuffer is a concurrency-safe buffer for capturing server output.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	raw := b.buf.String()
	if raw == "" {
		return nil
	}
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	return lines
}

func TestProtocolTypes(t *testing.T) {
	t.Run("Response serialization", func(t *testing.T) {
		resp := newResponse(json.RawMessage(`1`), map[string]bool{"ok": true})
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed["jsonrpc"] != "2.0" {
			t.Errorf("jsonrpc = %v, want 2.0", parsed["jsonrpc"])
		}
		result, ok := parsed["result"].(map[string]any)
		if !ok {
			t.Fatal("result is not a map")
		}
		if result["ok"] != true {
			t.Errorf("result.ok = %v, want true", result["ok"])
		}
	})

	t.Run("Error response serialization", func(t *testing.T) {
		resp := newErrorResponse(json.RawMessage(`2`), CodeMethodNotFound, "not found")
		data, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		errObj, ok := parsed["error"].(map[string]any)
		if !ok {
			t.Fatal("error is not a map")
		}
		if errObj["code"].(float64) != float64(CodeMethodNotFound) {
			t.Errorf("code = %v, want %d", errObj["code"], CodeMethodNotFound)
		}
		if errObj["message"] != "not found" {
			t.Errorf("message = %v, want 'not found'", errObj["message"])
		}
	})

	t.Run("Notification serialization", func(t *testing.T) {
		n := newNotification("state", map[string]string{"phase": "init"})
		data, err := json.Marshal(n)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		if parsed["jsonrpc"] != "2.0" {
			t.Errorf("jsonrpc = %v, want 2.0", parsed["jsonrpc"])
		}
		if parsed["method"] != "state" {
			t.Errorf("method = %v, want state", parsed["method"])
		}
		// Notifications must NOT have an id field
		if _, hasID := parsed["id"]; hasID {
			t.Error("notification should not have id field")
		}
	})

	t.Run("Error implements error interface", func(t *testing.T) {
		e := &Error{Code: CodeInternalError, Message: "boom"}
		var err error = e
		if err.Error() != "boom" {
			t.Errorf("Error() = %v, want boom", err.Error())
		}
	})
}

func TestServerDispatch(t *testing.T) {
	t.Run("unknown method returns MethodNotFound", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"nonexistent"}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error response")
		}
		if resp.Error.Code != CodeMethodNotFound {
			t.Errorf("code = %d, want %d", resp.Error.Code, CodeMethodNotFound)
		}
	})

	t.Run("invalid JSON returns parse error", func(t *testing.T) {
		input := "not json\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error response")
		}
		if resp.Error.Code != CodeParseError {
			t.Errorf("code = %d, want %d", resp.Error.Code, CodeParseError)
		}
	})

	t.Run("wrong jsonrpc version returns InvalidRequest", func(t *testing.T) {
		input := `{"jsonrpc":"1.0","id":1,"method":"getConfig"}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error response")
		}
		if resp.Error.Code != CodeInvalidRequest {
			t.Errorf("code = %d, want %d", resp.Error.Code, CodeInvalidRequest)
		}
	})

	t.Run("getConfig returns valid response", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"getConfig"}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error != nil {
			t.Fatalf("unexpected error: %v", resp.Error.Message)
		}
		result, ok := resp.Result.(map[string]any)
		if !ok {
			t.Fatal("result is not a map")
		}
		if _, ok := result["models"]; !ok {
			t.Error("result missing 'models' key")
		}
		if _, ok := result["presets"]; !ok {
			t.Error("result missing 'presets' key")
		}
		if _, ok := result["hasAPIKey"]; !ok {
			t.Error("result missing 'hasAPIKey' key")
		}
	})

	t.Run("submitTopic without session returns error", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"submitTopic","params":{"topic":"test"}}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		// Should return error since no session has been initialized
		if resp.Error == nil {
			t.Fatal("expected error response when session not initialized")
		}
	})

	t.Run("operatorMessage without session returns error", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"operatorMessage","params":{"message":"note"}}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error response when session not initialized")
		}
	})

	t.Run("operatorMessage with empty message returns invalid params", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"operatorMessage","params":{"message":""}}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error for empty message")
		}
		if resp.Error.Code != CodeInvalidParams {
			t.Fatalf("error code = %d, want %d", resp.Error.Code, CodeInvalidParams)
		}
	})

	t.Run("submitTopic with empty topic returns error", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"submitTopic","params":{"topic":""}}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error for empty topic")
		}
	})

	t.Run("getSession with invalid id returns error", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"getSession","params":{"id":"../../etc"}}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error == nil {
			t.Fatal("expected error for path traversal attempt")
		}
	})

	t.Run("shutdown returns ok", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"shutdown"}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) == 0 {
			t.Fatal("no output")
		}
		var resp Response
		if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error != nil {
			t.Fatalf("unexpected error: %v", resp.Error.Message)
		}
	})

	t.Run("empty lines are skipped", func(t *testing.T) {
		input := "\n\n" + `{"jsonrpc":"2.0","id":1,"method":"getConfig"}` + "\n\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) != 1 {
			t.Fatalf("expected 1 output line, got %d", len(lines))
		}
	})

	t.Run("multiple requests processed sequentially", func(t *testing.T) {
		input := `{"jsonrpc":"2.0","id":1,"method":"getConfig"}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"listSessions"}` + "\n" +
			`{"jsonrpc":"2.0","id":3,"method":"shutdown"}` + "\n"
		reader := strings.NewReader(input)
		output := &safeBuffer{}

		srv := NewServer(reader, output, SessionOpts{})
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Run(ctx)

		lines := output.Lines()
		if len(lines) != 3 {
			t.Fatalf("expected 3 output lines, got %d", len(lines))
		}

		// Check IDs are in order
		for i, line := range lines {
			var resp Response
			if err := json.Unmarshal([]byte(line), &resp); err != nil {
				t.Fatalf("line %d: %v", i, err)
			}
			var id float64
			if err := json.Unmarshal(resp.ID, &id); err != nil {
				t.Fatalf("line %d: parse id: %v", i, err)
			}
			if int(id) != i+1 {
				t.Errorf("line %d: id = %v, want %d", i, id, i+1)
			}
		}
	})
}

func TestServerContextCancellation(t *testing.T) {
	// Server should stop when context is cancelled, even if reader is still open
	reader, writer := io.Pipe()
	output := &safeBuffer{}

	srv := NewServer(reader, output, SessionOpts{})
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- srv.Run(ctx)
	}()

	// Cancel immediately
	cancel()
	_ = writer.Close()

	select {
	case err := <-done:
		if err != nil && err != context.Canceled {
			t.Errorf("unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop after context cancellation")
	}
}
