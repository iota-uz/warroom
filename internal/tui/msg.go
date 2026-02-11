package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom/internal/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	openai "github.com/sashabaranov/go-openai"
)

// Tea message types for driving the debate flow asynchronously.

// APICallResult is sent when an OpenRouter API call completes.
type APICallResult struct {
	ModelKey  string
	Content   string
	Reasoning string
	Prompt    int
	Complete  int
	Err       error
}

// DiscoveryResult is sent when discovery (Opus interview) returns a topic.
type DiscoveryResult struct {
	Topic string
	Err   error
}

// SmokeTestResult is sent after smoke test completes.
type SmokeTestResult struct {
	OK  bool
	Err error
}

// RoundSummaryResult is sent when round summary generation completes.
type RoundSummaryResult struct {
	Round   int
	Summary string
	Err     error
}

// AutoModResult is sent when auto-moderator analysis completes.
type AutoModResult struct {
	Round int
	Note  string
	Err   error
}

// UserInput is sent when the user submits a line (discovery or moderator pause).
type UserInput struct {
	Line string
}

// TopicLoadedMsg is sent when topic file has been read.
type TopicLoadedMsg struct {
	Topic string
	Err   error
}

// SessionLoadedMsg is sent when a session to resume has been loaded.
type SessionLoadedMsg struct {
	SessionDir  string
	Topic       string
	MasterMap   map[string]string
	ReverseMap  map[string]string
	History     map[int]map[string]string
	Summaries   map[int]string
	ResumeRound int
	Err         error
}

// RoundSummaryDone is sent when round summary generation completes.
type RoundSummaryDone struct {
	Round   int
	Summary string
	Err     error
}

// AutoModDone is sent when auto-moderator note is ready.
type AutoModDone struct {
	Round int
	Note  string
	Err   error
}

// SpinnerTickMsg is sent periodically to animate the spinner.
type SpinnerTickMsg time.Time

// spinnerTickCmd returns a Cmd that sends SpinnerTickMsg after 80ms.
func spinnerTickCmd() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg {
		return SpinnerTickMsg(t)
	})
}

// StreamPreviewMsg carries a streaming event from the model call to the TUI.
type StreamPreviewMsg struct {
	openrouter.StreamEvent
}

// ToolProgressMsg is sent when a tool call starts within a model's agentic loop.
type ToolProgressMsg struct {
	ModelKey string
	ToolName string
}

// listenForStream returns a Cmd that waits for the next StreamEvent from a channel.
// Returns nil when the channel is closed.
func listenForStream(ch <-chan openrouter.StreamEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return StreamPreviewMsg{ev}
	}
}

// progressExecutor wraps a ToolExecutor to send progress messages on a channel.
type progressExecutor struct {
	inner   openrouter.ToolExecutor
	ch      chan<- ToolProgressMsg
	modelKey string
}

func (p *progressExecutor) ExecuteTool(name string, args map[string]interface{}, sourceModel string, round int) (string, error) {
	p.ch <- ToolProgressMsg{ModelKey: p.modelKey, ToolName: name}
	return p.inner.ExecuteTool(name, args, sourceModel, round)
}

// ExtraTools forwards to the inner executor if it implements ExtraToolProvider.
func (p *progressExecutor) ExtraTools() []openai.Tool {
	if provider, ok := p.inner.(openrouter.ExtraToolProvider); ok {
		return provider.ExtraTools()
	}
	return nil
}

// DiscoveryStepResult is sent when a single discovery step completes.
type DiscoveryStepResult struct {
	Content   string            // text response
	ToolCalls []openai.ToolCall // non-empty if Opus called tools
	Prompt    int
	Complete  int
	Err       error
}

// DiscoveryStepCmd makes one discovery API call and returns DiscoveryStepResult.
func DiscoveryStepCmd(api openrouter.OpenRouterAPI, messages []openrouter.DiscoveryMessage, tools []openai.Tool, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		content, toolCalls, pt, ct, err := api.CallDiscoveryStep(messages, tools, maxTokens)
		return DiscoveryStepResult{
			Content:   content,
			ToolCalls: toolCalls,
			Prompt:    pt,
			Complete:  ct,
			Err:       err,
		}
	}
}

// DiscoveryStepStreamingCmd makes one discovery API call with streaming and returns DiscoveryStepResult.
// streamCh receives partial content events; the caller must NOT close it — this function closes it on completion.
func DiscoveryStepStreamingCmd(messages []openrouter.DiscoveryMessage, tools []openai.Tool, maxTokens int, streamCh chan openrouter.StreamEvent) tea.Cmd {
	return func() tea.Msg {
		defer close(streamCh)
		content, toolCalls, pt, ct, err := openrouter.CallDiscoveryStepStreaming(messages, tools, maxTokens, streamCh)
		return DiscoveryStepResult{
			Content:   content,
			ToolCalls: toolCalls,
			Prompt:    pt,
			Complete:  ct,
			Err:       err,
		}
	}
}

// parseAskInput parses the raw JSON arguments from an ask_user tool call.
func parseAskInput(argsJSON string) (AskInput, error) {
	var input AskInput
	if err := json.Unmarshal([]byte(argsJSON), &input); err != nil {
		return AskInput{}, fmt.Errorf("parse ask_user args: %w", err)
	}
	return input, nil
}

// APICallCmd returns a Cmd that calls OpenRouter and sends APICallResult.
func APICallCmd(api openrouter.OpenRouterAPI, modelKey string, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		content, pt, ct, err := api.Call(modelKey, messages, maxTokens)
		return APICallResult{
			ModelKey: modelKey,
			Content:  content,
			Prompt:   pt,
			Complete: ct,
			Err:      err,
		}
	}
}

// CallWithToolsStreamingCmd runs OpenRouter with streaming and tools, sending preview events on streamCh.
// streamCh is closed when the call completes.
func CallWithToolsStreamingCmd(
	api openrouter.OpenRouterAPI,
	modelKey string,
	messages []openrouter.Message,
	maxTokens int,
	roundN int,
	exec *debate.Executor,
	costDetail *debate.CostTracker,
	roundResults map[int]map[string]string,
	streamCh chan openrouter.StreamEvent,
) tea.Cmd {
	return func() tea.Msg {
		defer close(streamCh)
		exec.DebateHistory = roundResults
		exec.RoundForRecord = roundN
		var recordUsage func(int, string, int, int)
		if costDetail != nil {
			recordUsage = func(rn int, mk string, pt, ct int) { costDetail.Record(rn, mk, pt, ct) }
		}
		content, reasoning, err := openrouter.CallWithToolsStreaming(
			api, modelKey, messages, maxTokens, roundN, exec, true, nil, recordUsage, streamCh,
		)
		if err != nil {
			return APICallResult{ModelKey: modelKey, Err: err}
		}
		return APICallResult{ModelKey: modelKey, Content: content, Reasoning: reasoning}
	}
}

// CallWithToolsCmd runs OpenRouter with tools (agentic loop) and sends APICallResult.
// exec.DebateHistory and exec.RoundForRecord are set inside the Cmd from roundResults and roundN.
// If progressCh is non-nil, tool calls send ToolProgressMsg on it; the channel is closed when done.
func CallWithToolsCmd(
	api openrouter.OpenRouterAPI,
	modelKey string,
	messages []openrouter.Message,
	maxTokens int,
	roundN int,
	exec *debate.Executor,
	costDetail *debate.CostTracker,
	roundResults map[int]map[string]string,
	progressCh chan ToolProgressMsg,
) tea.Cmd {
	return func() tea.Msg {
		if progressCh != nil {
			defer close(progressCh)
		}
		exec.DebateHistory = roundResults
		exec.RoundForRecord = roundN
		var recordUsage func(int, string, int, int)
		if costDetail != nil {
			recordUsage = func(rn int, mk string, pt, ct int) { costDetail.Record(rn, mk, pt, ct) }
		}
		// Wrap executor with progress reporter if channel provided.
		var toolExec openrouter.ToolExecutor = exec
		if progressCh != nil {
			toolExec = &progressExecutor{inner: exec, ch: progressCh, modelKey: modelKey}
		}
		content, reasoning, err := api.CallWithTools(modelKey, messages, maxTokens, roundN, toolExec, true, nil, recordUsage)
		if err != nil {
			return APICallResult{ModelKey: modelKey, Err: err}
		}
		return APICallResult{ModelKey: modelKey, Content: content, Reasoning: reasoning, Err: nil}
	}
}

// RetryWithoutToolsCmd calls a model without tools (for garbage recovery).
func RetryWithoutToolsCmd(api openrouter.OpenRouterAPI, modelKey string, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		content, pt, ct, err := api.Call(modelKey, messages, maxTokens)
		return APICallResult{
			ModelKey:  modelKey,
			Content:   content,
			Prompt:    pt,
			Complete:  ct,
			Err:       err,
		}
	}
}

// loadTopicFileCmd reads a topic from a file and sends TopicLoadedMsg.
func loadTopicFileCmd(path string, fs sim.FS) tea.Cmd {
	return func() tea.Msg {
		b, err := fs.ReadFile(path)
		if err != nil {
			return TopicLoadedMsg{Err: err}
		}
		return TopicLoadedMsg{Topic: strings.TrimSpace(string(b))}
	}
}

// RoundSummaryCmd runs the summarizer and sends RoundSummaryDone.
func RoundSummaryCmd(api openrouter.OpenRouterAPI, round int, results map[string]string, topic string, speakingOrder [][]string, summarySystem string) tea.Cmd {
	return func() tea.Msg {
		// Build input in stable speaker order
		var parts []string
		if round >= 0 && round < len(speakingOrder) {
			order := speakingOrder[round]
			for _, k := range order {
				if v, ok2 := results[k]; ok2 {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
			for k, v := range results {
				if !sliceContains(order, k) {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
		} else {
			for k, v := range results {
				parts = append(parts, "---\n### "+k+"\n"+v)
			}
		}
		input := strings.Join(parts, "\n")
		if len(input) > 30000 {
			input = input[:30000] + "\n... [truncated]"
		}
		msgs := []openrouter.Message{
			{Role: "system", Content: summarySystem},
			{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
		}
		summary, _, _, err := api.Call("summarizer", msgs, 5000)
		if err != nil {
			return RoundSummaryDone{Round: round, Err: err}
		}
		return RoundSummaryDone{Round: round, Summary: summary}
	}
}

// AutoModCmd runs the auto-moderator and sends AutoModDone.
func AutoModCmd(api openrouter.OpenRouterAPI, round int, results map[string]string, speakingOrder [][]string, autoModSystem string) tea.Cmd {
	return func() tea.Msg {
		var parts []string
		if round >= 0 && round < len(speakingOrder) {
			order := speakingOrder[round]
			for _, k := range order {
				if v, ok2 := results[k]; ok2 {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
			for k, v := range results {
				if !sliceContains(order, k) {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
		} else {
			for k, v := range results {
				parts = append(parts, "---\n### "+k+"\n"+v)
			}
		}
		input := strings.Join(parts, "\n")
		if len(input) > 25000 {
			input = input[:25000] + "\n... [truncated]"
		}
		msgs := []openrouter.Message{
			{Role: "system", Content: autoModSystem},
			{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
		}
		note, _, _, err := api.Call("moderator", msgs, 500)
		if err != nil {
			return AutoModDone{Round: round, Err: err}
		}
		return AutoModDone{Round: round, Note: strings.TrimSpace(note)}
	}
}

// RunSummaryFromMessagesCmd runs the summarizer with pre-built messages (used when driving from engine).
func RunSummaryFromMessagesCmd(api openrouter.OpenRouterAPI, round int, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		summary, _, _, err := api.Call("summarizer", messages, maxTokens)
		if err != nil {
			return RoundSummaryDone{Round: round, Err: err}
		}
		return RoundSummaryDone{Round: round, Summary: summary}
	}
}

// RunAutoModFromMessagesCmd runs the auto-moderator with pre-built messages (used when driving from engine).
func RunAutoModFromMessagesCmd(api openrouter.OpenRouterAPI, round int, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		note, _, _, err := api.Call("moderator", messages, maxTokens)
		if err != nil {
			return AutoModDone{Round: round, Err: err}
		}
		return AutoModDone{Round: round, Note: strings.TrimSpace(note)}
	}
}

// LoadResumeCmd loads session state via the given loader and sends SessionLoadedMsg.
func LoadResumeCmd(sessionID string, loader session.SessionLoader) tea.Cmd {
	return func() tea.Msg {
		sessionDir, topic, master, reverse, hist, sums, resumeRound, err := loader.Load(sessionID)
		if err != nil {
			return SessionLoadedMsg{Err: err}
		}
		return SessionLoadedMsg{
			SessionDir:  sessionDir,
			Topic:       topic,
			MasterMap:   master,
			ReverseMap:  reverse,
			History:     hist,
			Summaries:   sums,
			ResumeRound: resumeRound,
		}
	}
}

func sliceContains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}
