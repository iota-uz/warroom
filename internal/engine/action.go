package engine

import (
	"github.com/iota-uz/warroom/internal/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
)

// Action represents an asynchronous operation the frontend should execute.
// The engine returns Actions from its Handle* methods; the frontend
// converts them to its native async mechanism (e.g. tea.Cmd for Bubble Tea,
// goroutines for a web server).
type Action interface {
	engineAction()
}

// NoneAction signals that no async work is needed.
type NoneAction struct{}

func (NoneAction) engineAction() {}

// CallAPIAction requests a simple LLM API call.
type CallAPIAction struct {
	ModelKey  string
	Messages  []openrouter.Message
	MaxTokens int
	API       openrouter.OpenRouterAPI
}

func (CallAPIAction) engineAction() {}

// CallDiscoveryAction requests a discovery step (Opus interview).
type CallDiscoveryAction struct {
	Messages  []openrouter.DiscoveryMessage
	Tools     []openai.Tool
	MaxTokens int
	API       openrouter.OpenRouterAPI
}

func (CallDiscoveryAction) engineAction() {}

// CallWithToolsAction requests an LLM call with tool execution.
// The engine has already configured the tool executor with the right context
// before returning this action.
type CallWithToolsAction struct {
	ModelKey    string
	Messages    []openrouter.Message
	MaxTokens   int
	Round       int
	API         openrouter.OpenRouterAPI
	Executor    openrouter.ToolExecutor
	CostTracker *debate.CostTracker
}

func (CallWithToolsAction) engineAction() {}

// SummarizeRoundAction requests round summary generation.
type SummarizeRoundAction struct {
	Round     int
	Messages  []openrouter.Message
	MaxTokens int
	API       openrouter.OpenRouterAPI
}

func (SummarizeRoundAction) engineAction() {}

// RunAutoModAction requests auto-moderator analysis.
type RunAutoModAction struct {
	Round     int
	Messages  []openrouter.Message
	MaxTokens int
	API       openrouter.OpenRouterAPI
}

func (RunAutoModAction) engineAction() {}

// LoadSessionAction requests loading a session for resume.
type LoadSessionAction struct {
	SessionID string
	Loader    SessionLoader
}

func (LoadSessionAction) engineAction() {}

// LoadTopicFileAction requests loading a topic from a file.
type LoadTopicFileAction struct {
	FilePath string
}

func (LoadTopicFileAction) engineAction() {}

// AskUserAction requests user input during discovery.
// ArgsJSON contains the raw tool call arguments; the frontend
// parses them into its native question format (e.g. AskInput for TUI).
type AskUserAction struct {
	ToolCallID string
	ArgsJSON   string
}

func (AskUserAction) engineAction() {}

// BatchAction represents multiple actions to execute in parallel.
type BatchAction struct {
	Actions []Action
}

func (BatchAction) engineAction() {}

// ErrorAction signals a fatal error. The engine has already set the error state.
type ErrorAction struct {
	Err error
}

func (ErrorAction) engineAction() {}
