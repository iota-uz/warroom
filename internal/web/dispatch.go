package web

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/iota-uz/warroom/debate"
)

// DispatchAction executes a debate.Action synchronously and returns the Result.
// If eventCh is non-nil and the provider implements StreamingProvider,
// streaming variants are used so partial content events are forwarded.
func DispatchAction(ctx context.Context, action debate.Action, cfg debate.RunConfig, state *debate.State, eventCh chan<- debate.StreamEvent) debate.Result {
	switch a := action.(type) {
	case debate.CallLLMAction:
		if cfg.Provider == nil {
			return debate.LLMResult{Err: fmt.Errorf("no provider configured")}
		}
		cr, err := cfg.Provider.Call(ctx, a.ModelID, a.Messages, a.MaxTokens)
		return debate.LLMResult{
			Content:          cr.Content,
			Reasoning:        cr.Reasoning,
			PromptTokens:     cr.PromptTokens,
			CompletionTokens: cr.CompletionTokens,
			Err:              err,
		}

	case debate.CallLLMWithToolsAction:
		if cfg.Provider == nil {
			return debate.LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		if eventCh != nil {
			return debate.ExecuteToolLoopStreaming(ctx, cfg.Provider, a, cfg.Tools, state, eventCh)
		}
		return debate.ExecuteToolLoop(ctx, cfg.Provider, a, cfg.Tools, state)

	case debate.CallModelTurnAction:
		if cfg.Provider == nil {
			return debate.LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		tcr, err := cfg.Provider.CallWithTools(ctx, a.ModelID, a.Messages, a.MaxTokens, a.Tools)
		return debate.LLMWithToolsResult{
			Content:          tcr.Content,
			Reasoning:        tcr.Reasoning,
			ToolCalls:        tcr.ToolCalls,
			PromptTokens:     tcr.PromptTokens,
			CompletionTokens: tcr.CompletionTokens,
			Err:              err,
		}

	case debate.CallDiscoveryAction:
		if cfg.Provider == nil {
			return debate.DiscoveryResult{Err: fmt.Errorf("no provider configured")}
		}
		if eventCh != nil {
			if sp, ok := cfg.Provider.(debate.StreamingProvider); ok {
				tcr, err := sp.CallDiscoveryStreaming(ctx, a.ModelID, a.Messages, a.MaxTokens, a.Tools, eventCh)
				return debate.DiscoveryResult{
					Content:          tcr.Content,
					ToolCalls:        tcr.ToolCalls,
					PromptTokens:     tcr.PromptTokens,
					CompletionTokens: tcr.CompletionTokens,
					Err:              err,
				}
			}
		}
		tcr, err := cfg.Provider.CallDiscovery(ctx, a.ModelID, a.Messages, a.MaxTokens, a.Tools)
		return debate.DiscoveryResult{
			Content:          tcr.Content,
			ToolCalls:        tcr.ToolCalls,
			PromptTokens:     tcr.PromptTokens,
			CompletionTokens: tcr.CompletionTokens,
			Err:              err,
		}

	case debate.PersistAction:
		return debate.ExecutePersist(a, cfg.Session, state, cfg.Agents)

	case debate.LoadFileAction:
		b, err := os.ReadFile(a.FilePath)
		if err != nil {
			return debate.FileResult{Err: err}
		}
		return debate.FileResult{Content: string(b)}

	case debate.LoadSessionAction:
		if cfg.Loader == nil {
			return debate.SessionResult{Err: fmt.Errorf("no session loader configured")}
		}
		chat, err := cfg.Loader.LoadChat(a.SessionID)
		if err != nil {
			return debate.SessionResult{Err: err}
		}
		return debate.SessionResult{
			SessionDir: chat.SessionDir,
			Topic:      chat.Topic,
			Chat:       chat,
		}

	case debate.BatchAction:
		results := make([]debate.Result, len(a.Actions))
		var wg sync.WaitGroup
		for i, sub := range a.Actions {
			wg.Add(1)
			go func(idx int, act debate.Action) {
				defer wg.Done()
				// All sub-actions share the same eventCh — events carry ModelKey
				// so the receiver can distinguish which model is streaming.
				results[idx] = DispatchAction(ctx, act, cfg, state, eventCh)
			}(i, sub)
		}
		wg.Wait()
		return debate.BatchResult{Results: results}

	case debate.ErrorAction:
		return debate.PersistResult(a)

	default:
		return debate.PersistResult{Err: fmt.Errorf("unsupported action type: %T", action)}
	}
}
