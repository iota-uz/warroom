package engine

import (
	"github.com/iota-uz/warroom/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
)

// ToolRegistry manages the available tools for debate rounds.
// Custom implementations can add domain-specific tools (e.g. code search,
// database queries, API calls to internal systems).
type ToolRegistry interface {
	// Definitions returns the tool schemas for a given round and model.
	// nativeSearch indicates the model has built-in web search.
	Definitions(round int, nativeSearch bool) []openai.Tool

	// Executor returns a ToolExecutor configured for the given round context.
	// The returned executor is valid for one model call and should not be reused.
	Executor() openrouter.ToolExecutor

	// PrepareForRound sets up the executor with the right context for a round.
	PrepareForRound(round int, debateHistory map[int]map[string]string)
}

// DefaultToolRegistry wraps the existing debate tools and executor.
type DefaultToolRegistry struct {
	exec openrouter.ToolExecutor
	// preparer is called to configure the executor for a round.
	preparer func(round int, history map[int]map[string]string)
}

// NewDefaultToolRegistry creates a ToolRegistry backed by the given executor.
// preparer is called before each round to configure the executor context.
func NewDefaultToolRegistry(exec openrouter.ToolExecutor, preparer func(round int, history map[int]map[string]string)) *DefaultToolRegistry {
	return &DefaultToolRegistry{exec: exec, preparer: preparer}
}

func (r *DefaultToolRegistry) Definitions(round int, nativeSearch bool) []openai.Tool {
	if nativeSearch {
		return openrouter.DebateToolsNoSearch
	}
	return openrouter.DebateTools
}

func (r *DefaultToolRegistry) Executor() openrouter.ToolExecutor {
	return r.exec
}

func (r *DefaultToolRegistry) PrepareForRound(round int, debateHistory map[int]map[string]string) {
	if r.preparer != nil {
		r.preparer(round, debateHistory)
	}
}
