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

// --- Tea message types ---

// APICallResult is sent when an OpenRouter API call completes.
type APICallResult struct {
	ModelKey string
	Content  string
	Prompt   int
	Complete int
	Err      error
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

// DiscoveryStepResult is sent when a single discovery step completes.
type DiscoveryStepResult struct {
	Content   string
	ToolCalls []openai.ToolCall
	Prompt    int
	Complete  int
	Err       error
}

// SpinnerTickMsg is sent periodically to animate the spinner.
type SpinnerTickMsg time.Time

func spinnerTickCmd() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg {
		return SpinnerTickMsg(t)
	})
}

// ToolProgressMsg is sent when a tool call starts within a model's agentic loop.
type ToolProgressMsg struct {
	ModelKey string
	ToolName string
}

func listenForProgress(ch <-chan ToolProgressMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// progressExecutor wraps a ToolExecutor to send progress messages.
type progressExecutor struct {
	inner    openrouter.ToolExecutor
	ch       chan<- ToolProgressMsg
	modelKey string
}

func (p *progressExecutor) ExecuteTool(name string, args map[string]interface{}, sourceModel string, round int) (string, error) {
	p.ch <- ToolProgressMsg{ModelKey: p.modelKey, ToolName: name}
	return p.inner.ExecuteTool(name, args, sourceModel, round)
}

// --- Command constructors ---

// APICallCmd calls OpenRouter and sends APICallResult.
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

// CallWithToolsCmd runs OpenRouter with tools and sends APICallResult.
func CallWithToolsCmd(
	api openrouter.OpenRouterAPI,
	modelKey string,
	messages []openrouter.Message,
	maxTokens int,
	roundN int,
	exec openrouter.ToolExecutor,
	costDetail *debate.CostTracker,
	roundResults map[int]map[string]string,
	progressCh chan ToolProgressMsg,
) tea.Cmd {
	return func() tea.Msg {
		if progressCh != nil {
			defer close(progressCh)
		}
		var recordUsage func(int, string, int, int)
		if costDetail != nil {
			recordUsage = func(rn int, mk string, pt, ct int) { costDetail.Record(rn, mk, pt, ct) }
		}
		var toolExec openrouter.ToolExecutor = exec
		if progressCh != nil {
			toolExec = &progressExecutor{inner: exec, ch: progressCh, modelKey: modelKey}
		}
		content, _, err := api.CallWithTools(modelKey, messages, maxTokens, roundN, toolExec, true, nil, recordUsage)
		if err != nil {
			return APICallResult{ModelKey: modelKey, Err: err}
		}
		return APICallResult{ModelKey: modelKey, Content: content}
	}
}

// summarizeRoundCmd calls the summarizer with pre-built messages.
func summarizeRoundCmd(api openrouter.OpenRouterAPI, round int, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		summary, _, _, err := api.Call("summarizer", messages, maxTokens)
		if err != nil {
			return RoundSummaryDone{Round: round, Err: err}
		}
		return RoundSummaryDone{Round: round, Summary: summary}
	}
}

// autoModCmd calls the moderator with pre-built messages.
func autoModCmd(api openrouter.OpenRouterAPI, round int, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		note, _, _, err := api.Call("moderator", messages, maxTokens)
		if err != nil {
			return AutoModDone{Round: round, Err: err}
		}
		return AutoModDone{Round: round, Note: strings.TrimSpace(note)}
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

// LoadResumeCmd loads session state and sends SessionLoadedMsg.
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

// parseAskInput parses the raw JSON arguments from an ask_user tool call.
func parseAskInput(argsJSON string) (AskInput, error) {
	var input AskInput
	if err := json.Unmarshal([]byte(argsJSON), &input); err != nil {
		return AskInput{}, fmt.Errorf("parse ask_user args: %w", err)
	}
	return input, nil
}
