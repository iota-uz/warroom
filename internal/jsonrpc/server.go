package jsonrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
)

// Server is a JSON-RPC 2.0 server that reads from an io.Reader and writes to an io.Writer.
// Messages are newline-delimited JSON (one message per line).
type Server struct {
	reader  io.Reader
	writer  io.Writer
	session *Session

	writeMu sync.Mutex // protects writer
}

// NewServer creates a new JSON-RPC server.
func NewServer(reader io.Reader, writer io.Writer, opts SessionOpts) *Server {
	s := &Server{
		reader: reader,
		writer: writer,
	}
	s.session = newSession(s, opts)
	return s
}

// Run starts the server's read loop. It blocks until the reader is closed or the context is cancelled.
func (s *Server) Run(ctx context.Context) error {
	scanner := bufio.NewScanner(s.reader)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024) // 1MB max line

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var req Request
		if err := json.Unmarshal(line, &req); err != nil {
			s.sendResponse(newErrorResponse(nil, CodeParseError, "parse error: "+err.Error()))
			continue
		}

		if req.JSONRPC != jsonrpcVersion {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidRequest, "invalid jsonrpc version"))
			continue
		}

		s.dispatch(ctx, req)
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scanner: %w", err)
	}
	return nil
}

// dispatch routes a request to the appropriate handler.
func (s *Server) dispatch(ctx context.Context, req Request) {
	switch req.Method {
	case "initialize":
		s.handleInitialize(ctx, req)
	case "submitTopic":
		s.handleSubmitTopic(req)
	case "answerUser":
		s.handleAnswerUser(req)
	case "forceVote":
		s.handleForceVote(req)
	case "operatorMessage":
		s.handleOperatorMessage(req)
	case "getConfig":
		s.handleGetConfig(req)
	case "listSessions":
		s.handleListSessions(req)
	case "getSession":
		s.handleGetSession(req)
	case "shutdown":
		s.handleShutdown(req)
	default:
		s.sendResponse(newErrorResponse(req.ID, CodeMethodNotFound, "method not found: "+req.Method))
	}
}

// sendResponse writes a JSON-RPC response to the writer.
func (s *Server) sendResponse(resp Response) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	data, err := json.Marshal(resp)
	if err != nil {
		log.Printf("jsonrpc: marshal response: %v", err)
		return
	}
	data = append(data, '\n')
	if _, err := s.writer.Write(data); err != nil {
		log.Printf("jsonrpc: write response: %v", err)
	}
}

// sendNotification writes a JSON-RPC notification to the writer.
func (s *Server) sendNotification(method string, params any) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	n := newNotification(method, params)
	data, err := json.Marshal(n)
	if err != nil {
		log.Printf("jsonrpc: marshal notification: %v", err)
		return
	}
	data = append(data, '\n')
	if _, err := s.writer.Write(data); err != nil {
		log.Printf("jsonrpc: write notification: %v", err)
	}
}

// --- Method handlers ---

func (s *Server) handleInitialize(ctx context.Context, req Request) {
	var params struct {
		Topic     string `json:"topic"`
		Preset    string `json:"preset"`
		Cheap     bool   `json:"cheap"`
		SessionID string `json:"sessionId"`
	}
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "invalid params: "+err.Error()))
			return
		}
	}

	snap, err := s.session.Initialize(ctx, params.Topic, params.Preset, params.SessionID, params.Cheap)
	if err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, map[string]any{"state": snap}))
}

func (s *Server) handleSubmitTopic(req Request) {
	var params struct {
		Topic string `json:"topic"`
	}
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "invalid params: "+err.Error()))
			return
		}
	}
	if params.Topic == "" {
		s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "topic is required"))
		return
	}
	if err := s.session.SubmitTopic(params.Topic); err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, map[string]bool{"ok": true}))
}

func (s *Server) handleAnswerUser(req Request) {
	var params struct {
		ToolCallID string `json:"toolCallID"`
		Answer     string `json:"answer"`
	}
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "invalid params: "+err.Error()))
			return
		}
	}
	if err := s.session.AnswerUser(params.ToolCallID, params.Answer); err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, map[string]bool{"ok": true}))
}

func (s *Server) handleForceVote(req Request) {
	if err := s.session.ForceVote(); err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, map[string]bool{"ok": true}))
}

func (s *Server) handleOperatorMessage(req Request) {
	var params struct {
		Message string `json:"message"`
	}
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "invalid params: "+err.Error()))
			return
		}
	}
	if strings.TrimSpace(params.Message) == "" {
		s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "message is required"))
		return
	}
	if err := s.session.OperatorMessage(params.Message); err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, map[string]bool{"ok": true}))
}

func (s *Server) handleGetConfig(req Request) {
	cfg := s.session.GetConfig()
	s.sendResponse(newResponse(req.ID, cfg))
}

func (s *Server) handleListSessions(req Request) {
	sessions := s.session.ListSessions()
	s.sendResponse(newResponse(req.ID, map[string]any{"sessions": sessions}))
}

func (s *Server) handleGetSession(req Request) {
	var params struct {
		ID string `json:"id"`
	}
	if req.Params != nil {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "invalid params: "+err.Error()))
			return
		}
	}
	if params.ID == "" {
		s.sendResponse(newErrorResponse(req.ID, CodeInvalidParams, "id is required"))
		return
	}
	data, err := s.session.GetSession(params.ID)
	if err != nil {
		s.sendResponse(newErrorResponse(req.ID, CodeInternalError, err.Error()))
		return
	}
	s.sendResponse(newResponse(req.ID, data))
}

func (s *Server) handleShutdown(req Request) {
	s.session.Shutdown()
	s.sendResponse(newResponse(req.ID, map[string]bool{"ok": true}))
}
