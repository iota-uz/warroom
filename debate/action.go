package debate

// Action represents an intent returned by a Step. The Runner dispatches it
// to the appropriate subsystem (Provider, ToolRegistry, Session, etc.)
// and feeds the Result back to the Step.
//
// Actions carry intent (what), not dependencies (who). No API/Provider
// references live in actions.
type Action interface {
	debateAction() // sealed
}

// Result represents the outcome of a dispatched Action.
type Result interface {
	debateResult() // sealed
}

// --- Concrete Actions ---

// DoneAction signals that the current step is complete.
// The Runner advances to the next step in the pipeline.
type DoneAction struct{}

func (DoneAction) debateAction() {}

// CallLLMAction requests a simple LLM call (no tools).
type CallLLMAction struct {
	ModelID   string
	Messages  []Message
	MaxTokens int
	// Tag identifies which model key this call is for (e.g. "gpt", "summarizer").
	// Used by the Runner for cost tracking and activity logging.
	Tag string
}

func (CallLLMAction) debateAction() {}

// CallLLMWithToolsAction requests an LLM call with tool definitions.
// The Runner uses its ToolRegistry to build tool schemas and execute tool calls.
// The full tool loop (LLM call → tool execution → LLM call → ...) is handled
// by the Runner's dispatch, not by the Step.
type CallLLMWithToolsAction struct {
	ModelID   string
	Messages  []Message
	MaxTokens int
	Tools     []ToolSchema
	Tag       string
}

func (CallLLMWithToolsAction) debateAction() {}

// CallModelTurnAction requests one room-turn model call with tools.
// Unlike CallLLMWithToolsAction, this action does not run an automatic tool loop.
// The step handles tool execution and follow-up calls explicitly.
type CallModelTurnAction struct {
	ModelID   string
	Messages  []Message
	MaxTokens int
	Tools     []ToolSchema
	Tag       string
}

func (CallModelTurnAction) debateAction() {}

// CallDiscoveryAction requests a discovery-phase LLM call with tool definitions.
type CallDiscoveryAction struct {
	ModelID   string
	Messages  []DiscoveryMessage
	Tools     []ToolSchema
	MaxTokens int
}

func (CallDiscoveryAction) debateAction() {}

// AskUserAction requests user input. The frontend presents the questions
// and sends the answer back as UserAnswerResult.
type AskUserAction struct {
	ToolCallID string
	ArgsJSON   string // raw JSON for the ask_user tool call
}

func (AskUserAction) debateAction() {}

// PersistAction requests writing data to the session directory.
type PersistAction struct {
	Op   PersistOp
	Data interface{} // operation-specific payload
}

// PersistOp identifies the type of persistence operation.
type PersistOp int

const (
	PersistTopic PersistOp = iota
	PersistAnonymization
	PersistRoundModel
	PersistRound
	PersistRoundSummary
	PersistVerdict
	PersistCostReport
	PersistKnowledgeBase
	PersistChatState
)

func (PersistAction) debateAction() {}

// LoadFileAction requests loading a file from the filesystem.
type LoadFileAction struct {
	FilePath string
}

func (LoadFileAction) debateAction() {}

// LoadSessionAction requests loading a session for resume.
type LoadSessionAction struct {
	SessionID string
}

func (LoadSessionAction) debateAction() {}

// BatchAction represents multiple actions to execute in parallel.
type BatchAction struct {
	Actions []Action
}

func (BatchAction) debateAction() {}

// ErrorAction signals a fatal error. The step has already set the error on State.
type ErrorAction struct {
	Err error
}

func (ErrorAction) debateAction() {}

// NoneAction signals that no async work is needed.
// The Step is waiting for external input (e.g. user typing a topic).
type NoneAction struct{}

func (NoneAction) debateAction() {}

// --- Concrete Results ---

// LLMResult is the result of a CallLLMAction.
type LLMResult struct {
	Content          string
	Reasoning        string
	PromptTokens     int
	CompletionTokens int
	Err              error
}

func (LLMResult) debateResult() {}

// LLMWithToolsResult is the result of a CallLLMWithToolsAction.
// Content is the final text after all tool loops complete.
type LLMWithToolsResult struct {
	Content          string
	Reasoning        string
	ToolCalls        []ToolCall
	PromptTokens     int
	CompletionTokens int
	Err              error
}

func (LLMWithToolsResult) debateResult() {}

// DiscoveryResult is the result of a CallDiscoveryAction.
type DiscoveryResult struct {
	Content          string
	ToolCalls        []ToolCall
	PromptTokens     int
	CompletionTokens int
	Err              error
}

func (DiscoveryResult) debateResult() {}

// UserAnswerResult is the result of an AskUserAction.
type UserAnswerResult struct {
	ToolCallID string
	Answer     string
	Cancelled  bool
}

func (UserAnswerResult) debateResult() {}

// OperatorMessageResult is an operator-injected free-form message in chat room mode.
type OperatorMessageResult struct {
	Message string
}

func (OperatorMessageResult) debateResult() {}

// PersistResult is the result of a PersistAction.
type PersistResult struct {
	Err error
}

func (PersistResult) debateResult() {}

// FileResult is the result of a LoadFileAction.
type FileResult struct {
	Content string
	Err     error
}

func (FileResult) debateResult() {}

// SessionResult is the result of a LoadSessionAction.
type SessionResult struct {
	SessionDir string
	Topic      string
	Chat       ChatSessionSnapshot
	Err        error
}

func (SessionResult) debateResult() {}

// BatchResult is the result of a BatchAction.
// Results are in the same order as BatchAction.Actions.
type BatchResult struct {
	Results []Result
}

func (BatchResult) debateResult() {}

// ForceVoteResult is an external control signal from the operator.
type ForceVoteResult struct {
	ByUser bool
}

func (ForceVoteResult) debateResult() {}
