package engine

import (
	"context"
	"fmt"
	"sort"
)

// RunResult captures the outcome of a synchronous engine run.
type RunResult struct {
	Verdict          string
	RoundResults     map[int]map[string]string
	Summaries        map[int]string
	TotalCost        float64
	PromptTokens     int
	CompletionTokens int
	LogLines         []string
}

// Run drives the engine synchronously to completion. It loops through the
// action-dispatch cycle, executing each action inline. Designed for
// programmatic use (eval, scripts) where no TUI is needed.
//
// The engine must be configured with InitialTopic and NoDiscovery=true.
// Actions that require user interaction (AskUserAction, LoadSessionAction,
// LoadTopicFileAction) are not supported and cause an error.
func (e *Engine) Run(ctx context.Context) (RunResult, error) {
	// Init the engine — assume API key is available.
	action := e.Init(true)

	for {
		if err := ctx.Err(); err != nil {
			return RunResult{}, fmt.Errorf("context cancelled: %w", err)
		}

		if e.phase.IsTerminal() {
			break
		}

		// NoneAction in a non-terminal phase means the engine is waiting for
		// input we can't provide (topic input, API key setup, etc.).
		if _, none := action.(NoneAction); none {
			return RunResult{}, fmt.Errorf("engine stalled in phase %s: requires interactive input", e.phase)
		}

		action = e.executeAction(ctx, action)
	}

	if e.phase == PhaseError {
		return RunResult{}, fmt.Errorf("engine error: %w", e.err)
	}

	// Extract verdict from the last round results (sorted for determinism).
	lastRound := e.format.RoundCount() - 1
	var verdict string
	if r5, ok := e.roundResults[lastRound]; ok {
		keys := make([]string, 0, len(r5))
		for k := range r5 {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			verdict += r5[k] + "\n"
		}
	}

	return RunResult{
		Verdict:          verdict,
		RoundResults:     e.roundResults,
		Summaries:        e.roundSummaries,
		TotalCost:        e.TotalCost(),
		PromptTokens:     e.PromptTokens(),
		CompletionTokens: e.CompletionTokens(),
		LogLines:         e.logLines,
	}, nil
}

// executeAction dispatches a single action synchronously and feeds the result
// back to the engine, returning the next action.
func (e *Engine) executeAction(ctx context.Context, action Action) Action {
	switch a := action.(type) {
	case NoneAction:
		// No-op; engine should have advanced phase already.
		// If we're stuck, this is a bug.
		return NoneAction{}

	case CallAPIAction:
		if err := ctx.Err(); err != nil {
			return e.setError(fmt.Errorf("context cancelled: %w", err))
		}
		content, pt, ct, err := a.API.Call(a.ModelKey, a.Messages, a.MaxTokens)
		return e.HandleAPIResult(a.ModelKey, content, pt, ct, err)

	case CallWithToolsAction:
		if err := ctx.Err(); err != nil {
			return e.setError(fmt.Errorf("context cancelled: %w", err))
		}
		var recordUsage func(int, string, int, int)
		if a.CostTracker != nil {
			ct := a.CostTracker
			recordUsage = func(rn int, mk string, pt, comp int) { ct.Record(rn, mk, pt, comp) }
		}
		content, _, err := a.API.CallWithTools(
			a.ModelKey, a.Messages, a.MaxTokens, a.Round,
			a.Executor, true, nil, recordUsage,
		)
		if err != nil {
			return e.HandleAPIResult(a.ModelKey, "", 0, 0, err)
		}
		return e.HandleAPIResult(a.ModelKey, content, 0, 0, nil)

	case SummarizeRoundAction:
		if err := ctx.Err(); err != nil {
			return e.setError(fmt.Errorf("context cancelled: %w", err))
		}
		content, pt, ct, err := a.API.Call("summarizer", a.Messages, a.MaxTokens)
		e.cost.Record(pt, ct)
		return e.HandleSummaryDone(a.Round, content, err)

	case RunAutoModAction:
		if err := ctx.Err(); err != nil {
			return e.setError(fmt.Errorf("context cancelled: %w", err))
		}
		content, pt, ct, err := a.API.Call("moderator", a.Messages, a.MaxTokens)
		e.cost.Record(pt, ct)
		return e.HandleAutoModDone(a.Round, content, err)

	case ErrorAction:
		// Engine already set the error state.
		return NoneAction{}

	case CallDiscoveryAction:
		// Discovery shouldn't happen in eval mode, but handle gracefully.
		return e.setError(fmt.Errorf("discovery not supported in Run() mode"))

	case AskUserAction:
		return e.setError(fmt.Errorf("user interaction not supported in Run() mode"))

	case LoadSessionAction:
		return e.setError(fmt.Errorf("session loading not supported in Run() mode"))

	case LoadTopicFileAction:
		return e.setError(fmt.Errorf("topic file loading not supported in Run() mode"))

	case BatchAction:
		// Execute batch actions sequentially in programmatic mode.
		var last Action = NoneAction{}
		for _, sub := range a.Actions {
			if err := ctx.Err(); err != nil {
				return e.setError(fmt.Errorf("context cancelled: %w", err))
			}
			last = e.executeAction(ctx, sub)
		}
		return last

	default:
		return e.setError(fmt.Errorf("unknown action type: %T", action))
	}
}
