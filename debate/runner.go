package debate

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// RunConfig holds all dependencies and configuration for a debate run.
type RunConfig struct {
	Provider  Provider
	Agents    *AgentSet
	Prompter  PromptBuilder
	Session   SessionWriter
	Loader    SessionLoader
	Tools     *ToolRegistry
	State     *State // if nil, NewState() is used
	Streaming bool   // true to use StreamingProvider when available
}

// Runner executes a Pipeline by stepping through StepDefs in order,
// dispatching Actions from each Step to the configured subsystems,
// and feeding Results back to the Step.
type Runner struct {
	pipeline Pipeline
	config   RunConfig
	state    *State

	// Runtime state
	stepIdx  int  // current step index in pipeline
	step     Step // current step instance
	started  bool
	finished bool
}

// NewRunner creates a Runner for the given pipeline and config.
func NewRunner(pipeline Pipeline, config RunConfig) *Runner {
	state := config.State
	if state == nil {
		state = NewState()
	}
	return &Runner{
		pipeline: pipeline,
		config:   config,
		state:    state,
	}
}

// State returns the current state pointer. The TUI reads this in View().
func (r *Runner) State() *State {
	return r.state
}

// Config returns the runner's configuration.
func (r *Runner) Config() RunConfig {
	return r.config
}

// --- Async API (for TUI) ---

// Init starts the runner and returns the first Action to dispatch.
// The TUI converts this to a tea.Cmd via toCmd().
func (r *Runner) Init() Action {
	if r.started {
		return NoneAction{}
	}
	r.started = true
	return r.advanceToNextStep()
}

// Handle processes the Result from a dispatched Action and returns the next Action.
// This is the core of the async event loop.
func (r *Runner) Handle(result Result) Action {
	if r.finished || r.step == nil {
		return NoneAction{}
	}
	action := r.step.Handle(r.state, result)
	return r.processAction(action)
}

func (r *Runner) processAction(action Action) Action {
	if _, ok := action.(DoneAction); ok {
		return r.advanceToNextStep()
	}
	return action
}

func (r *Runner) advanceToNextStep() Action {
	for r.stepIdx < len(r.pipeline.Steps) {
		def := r.pipeline.Steps[r.stepIdx]
		r.stepIdx++

		// Check skip condition.
		if def.Skip != nil && def.Skip(r.state) {
			continue
		}

		// Create and initialize the step.
		r.step = def.New()
		action := r.step.Init(r.state)
		return r.processAction(action)
	}

	// All steps complete.
	r.finished = true
	if r.state.Phase != PhaseError {
		r.state.Phase = PhaseComplete
		r.state.StatusLine = "Debate complete."
	}
	return NoneAction{}
}

// --- Sync API (for eval/headless) ---

// ProgressFunc is called during Run() on phase transitions.
type ProgressFunc func(phase Phase, status string)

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

// Run drives the runner synchronously to completion.
// Designed for eval/scripts where no TUI is needed.
func Run(ctx context.Context, pipeline Pipeline, config RunConfig, onProgress ProgressFunc) (RunResult, error) {
	runner := NewRunner(pipeline, config)
	action := runner.Init()

	var lastPhase Phase
	var lastModelIx int
	maxSteps := 2000

	for step := 0; step < maxSteps; step++ {
		if err := ctx.Err(); err != nil {
			return RunResult{}, fmt.Errorf("context cancelled: %w", err)
		}

		if runner.state.Phase.IsTerminal() {
			break
		}

		// Emit progress on phase or model transitions.
		if onProgress != nil && (runner.state.Phase != lastPhase || runner.state.CurrentModelIx != lastModelIx) {
			status := string(runner.state.Phase)
			if runner.state.Phase == PhaseRound && config.Agents != nil {
				roundName := config.Agents.RoundName(runner.state.CurrentRound)
				order := config.Agents.SpeakingOrderForRound(runner.state.CurrentRound)
				modelKey := ""
				if runner.state.CurrentModelIx < len(order) {
					modelKey = order[runner.state.CurrentModelIx]
				}
				status = fmt.Sprintf("Round %d/%d %s — model %s (%d/%d)",
					runner.state.CurrentRound+1, config.Agents.RoundCount(), roundName,
					modelKey, runner.state.CurrentModelIx+1, len(order))
			}
			onProgress(runner.state.Phase, status)
			lastPhase = runner.state.Phase
			lastModelIx = runner.state.CurrentModelIx
		}

		// NoneAction in a non-terminal phase means waiting for interactive input.
		if _, none := action.(NoneAction); none {
			return RunResult{}, fmt.Errorf("runner stalled in phase %s: requires interactive input", runner.state.Phase)
		}

		// Dispatch action synchronously.
		result := dispatchSync(ctx, action, runner, config)
		action = runner.Handle(result)
	}

	if runner.state.Phase == PhaseError {
		return RunResult{}, fmt.Errorf("engine error: %w", runner.state.Err)
	}

	// Build verdict from last round results.
	var verdict string
	if config.Agents != nil {
		lastRound := config.Agents.RoundCount() - 1
		if r5, ok := runner.state.RoundResults[lastRound]; ok {
			keys := make([]string, 0, len(r5))
			for k := range r5 {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				verdict += r5[k] + "\n"
			}
		}
	}

	return RunResult{
		Verdict:          verdict,
		RoundResults:     runner.state.RoundResults,
		Summaries:        runner.state.RoundSummaries,
		TotalCost:        runner.state.TotalCost(),
		PromptTokens:     runner.state.Cost.PromptTokens(),
		CompletionTokens: runner.state.Cost.CompletionTokens(),
		LogLines:         runner.state.LogLines,
	}, nil
}

// dispatchSync executes an action synchronously and returns the result.
func dispatchSync(ctx context.Context, action Action, runner *Runner, config RunConfig) Result {
	switch a := action.(type) {
	case CallLLMAction:
		if config.Provider == nil {
			return LLMResult{Err: fmt.Errorf("no provider configured")}
		}
		cr, err := config.Provider.Call(ctx, a.ModelID, a.Messages, a.MaxTokens)
		return LLMResult{
			Content:          cr.Content,
			Reasoning:        cr.Reasoning,
			PromptTokens:     cr.PromptTokens,
			CompletionTokens: cr.CompletionTokens,
			Err:              err,
		}

	case CallLLMWithToolsAction:
		if config.Provider == nil {
			return LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		result := ExecuteToolLoop(ctx, config.Provider, a, config.Tools, runner.state)
		return result

	case CallModelTurnAction:
		if config.Provider == nil {
			return LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		tcr, err := config.Provider.CallWithTools(ctx, a.ModelID, a.Messages, a.MaxTokens, a.Tools)
		return LLMWithToolsResult{
			Content:          tcr.Content,
			Reasoning:        tcr.Reasoning,
			ToolCalls:        tcr.ToolCalls,
			PromptTokens:     tcr.PromptTokens,
			CompletionTokens: tcr.CompletionTokens,
			Err:              err,
		}

	case CallDiscoveryAction:
		return DiscoveryResult{Err: fmt.Errorf("discovery not supported in Run() mode")}

	case AskUserAction:
		return UserAnswerResult{Cancelled: true}

	case PersistAction:
		return ExecutePersist(a, config.Session, runner.state, config.Agents)

	case LoadFileAction:
		return FileResult{Err: fmt.Errorf("file loading not supported in Run() mode")}

	case LoadSessionAction:
		if config.Loader == nil {
			return SessionResult{Err: fmt.Errorf("no session loader configured")}
		}
		chat, err := config.Loader.LoadChat(a.SessionID)
		if err != nil {
			return SessionResult{Err: err}
		}
		return SessionResult{SessionDir: chat.SessionDir, Topic: chat.Topic, Chat: chat}

	case ErrorAction:
		runner.state.SetError(a.Err)
		return PersistResult{} // dummy result

	case BatchAction:
		results := make([]Result, len(a.Actions))
		var wg sync.WaitGroup
		for i, sub := range a.Actions {
			wg.Add(1)
			go func(idx int, act Action) {
				defer wg.Done()
				results[idx] = dispatchSync(ctx, act, runner, config)
			}(i, sub)
		}
		wg.Wait()
		return BatchResult{Results: results}

	default:
		return PersistResult{Err: fmt.Errorf("unknown action type: %T", action)}
	}
}

// ExecuteToolLoop runs the full multi-turn tool loop for a CallLLMWithToolsAction.
func ExecuteToolLoop(ctx context.Context, provider Provider, action CallLLMWithToolsAction, tools *ToolRegistry, state *State) LLMWithToolsResult {
	const maxIter = 3
	const maxCallsPerResponse = 3

	msgs := action.Messages
	var totalPT, totalCT int
	var finalReasoning string

	for iter := 0; iter <= maxIter; iter++ {
		var schemas []ToolSchema
		if iter < maxIter && tools != nil && len(action.Tools) > 0 {
			schemas = action.Tools
		}

		tcr, err := provider.CallWithTools(ctx, action.ModelID, msgs, action.MaxTokens, schemas)
		if err != nil {
			return LLMWithToolsResult{Err: err}
		}
		totalPT += tcr.PromptTokens
		totalCT += tcr.CompletionTokens
		if tcr.Reasoning != "" {
			finalReasoning = tcr.Reasoning
		}

		if len(tcr.ToolCalls) == 0 || iter >= maxIter || tools == nil {
			return LLMWithToolsResult{
				Content:          tcr.Content,
				Reasoning:        finalReasoning,
				ToolCalls:        tcr.ToolCalls,
				PromptTokens:     totalPT,
				CompletionTokens: totalCT,
			}
		}

		tcs := tcr.ToolCalls
		if len(tcs) > maxCallsPerResponse {
			tcs = tcs[:maxCallsPerResponse]
		}

		// Append assistant message with tool calls.
		assistantMsg := Message{Role: "assistant", Content: tcr.Content, ToolCalls: tcs}
		msgs = append(msgs, assistantMsg)

		// Execute tools and append results.
		for _, tc := range tcs {
			tctx := ToolContext{
				Round:       0, // would need to pass round through
				SourceModel: action.Tag,
				State:       state,
			}
			result, _ := tools.Execute(ctx, tctx, tc.Name, []byte(tc.Arguments))
			msgs = append(msgs, Message{Role: "tool", Content: result, ToolCallID: tc.ID})
		}
	}

	return LLMWithToolsResult{Err: fmt.Errorf("max tool iterations reached")}
}

// ExecuteToolLoopStreaming is like ExecuteToolLoop but uses StreamingProvider
// to forward partial content events on eventCh. If the provider does not
// implement StreamingProvider, it falls back to ExecuteToolLoop.
func ExecuteToolLoopStreaming(ctx context.Context, provider Provider, action CallLLMWithToolsAction, tools *ToolRegistry, state *State, eventCh chan<- StreamEvent) LLMWithToolsResult {
	sp, ok := provider.(StreamingProvider)
	if !ok {
		return ExecuteToolLoop(ctx, provider, action, tools, state)
	}

	const maxIter = 3
	const maxCallsPerResponse = 3

	msgs := action.Messages
	var totalPT, totalCT int
	var finalReasoning string

	for iter := 0; iter <= maxIter; iter++ {
		var schemas []ToolSchema
		if iter < maxIter && tools != nil && len(action.Tools) > 0 {
			schemas = action.Tools
		}

		tcr, err := sp.CallWithToolsStreaming(ctx, action.ModelID, msgs, action.MaxTokens, schemas, eventCh)
		if err != nil {
			return LLMWithToolsResult{Err: err}
		}
		totalPT += tcr.PromptTokens
		totalCT += tcr.CompletionTokens
		if tcr.Reasoning != "" {
			finalReasoning = tcr.Reasoning
		}

		if len(tcr.ToolCalls) == 0 || iter >= maxIter || tools == nil {
			return LLMWithToolsResult{
				Content:          tcr.Content,
				Reasoning:        finalReasoning,
				ToolCalls:        tcr.ToolCalls,
				PromptTokens:     totalPT,
				CompletionTokens: totalCT,
			}
		}

		tcs := tcr.ToolCalls
		if len(tcs) > maxCallsPerResponse {
			tcs = tcs[:maxCallsPerResponse]
		}

		// Append assistant message with tool calls.
		assistantMsg := Message{Role: "assistant", Content: tcr.Content, ToolCalls: tcs}
		msgs = append(msgs, assistantMsg)

		// Execute tools and append results.
		for _, tc := range tcs {
			tctx := ToolContext{
				Round:       0,
				SourceModel: action.Tag,
				State:       state,
			}
			result, _ := tools.Execute(ctx, tctx, tc.Name, []byte(tc.Arguments))
			msgs = append(msgs, Message{Role: "tool", Content: result, ToolCallID: tc.ID})
		}
	}

	return LLMWithToolsResult{Err: fmt.Errorf("max tool iterations reached")}
}

// ExecutePersist dispatches a PersistAction to the SessionWriter.
// It auto-creates the session directory on the first persist operation.
func ExecutePersist(a PersistAction, session SessionWriter, state *State, agents *AgentSet) PersistResult {
	if session == nil {
		return PersistResult{}
	}
	// Auto-create session directory on first persist.
	state.Mu().Lock()
	if state.SessionDir == "" {
		topic := state.Topic
		dir, err := session.EnsureDir(topic)
		if err != nil {
			state.Mu().Unlock()
			return PersistResult{Err: err}
		}
		state.SessionDir = dir
	}
	state.Mu().Unlock()

	// Read fields under read lock for persist operations that need them.
	switch a.Op {
	case PersistTopic:
		state.Mu().RLock()
		topic := state.Topic
		state.Mu().RUnlock()
		return PersistResult{Err: session.WriteTopic(topic)}
	case PersistAnonymization:
		return PersistResult{Err: session.WriteAnonymization(state.Anon.MasterMap, state.Anon.ReverseMap, state.Anon.GetMappingText())}
	case PersistRoundModel:
		if d, ok := a.Data.(PersistRoundModelData); ok {
			return PersistResult{Err: session.WriteRoundModel(d.Round, d.ModelKey, d.Text, d.Reasoning)}
		}
	case PersistRound:
		if d, ok := a.Data.(PersistRoundData); ok {
			state.Mu().RLock()
			topic := state.Topic
			state.Mu().RUnlock()
			var order [][]string
			if agents != nil {
				order = agents.SpeakingOrderMatrix()
			}
			return PersistResult{Err: session.WriteRound(d.Round, d.Name, topic, d.Results, order)}
		}
	case PersistRoundSummary:
		if d, ok := a.Data.(PersistRoundSummaryData); ok {
			return PersistResult{Err: session.WriteRoundSummary(d.Round, d.Summary)}
		}
	case PersistVerdict:
		if d, ok := a.Data.(PersistVerdictData); ok {
			state.Mu().RLock()
			topic := state.Topic
			mappingText := state.Anon.GetMappingText()
			state.Mu().RUnlock()
			return PersistResult{Err: session.WriteVerdict(
				topic, mappingText,
				d.R4, d.R5, d.TotalCost, d.VoteDetails,
				d.VerdictTitle, d.SynthLabel, d.VoteLabel,
			)}
		}
	case PersistCostReport:
		if d, ok := a.Data.(PersistCostReportData); ok {
			return PersistResult{Err: session.WriteCostReport(d.Report)}
		}
	case PersistKnowledgeBase:
		if d, ok := a.Data.(PersistKBData); ok {
			return PersistResult{Err: session.WriteKnowledgeBase(d.Data)}
		}
	case PersistChatState:
		state.Mu().RLock()
		snap := ChatSessionSnapshot{
			SessionDir:       state.SessionDir,
			Topic:            state.Topic,
			Phase:            state.Phase,
			CurrentTurn:      state.CurrentTurn,
			CurrentSpeaker:   state.CurrentSpeaker,
			CurrentSpeakerIx: state.CurrentSpeakerIx,
			Transcript:       append([]TranscriptEvent(nil), state.Transcript...),
			Anchor:           state.Anchor,
			VoteIntents:      make(map[string]bool, len(state.VoteIntents)),
			VotingStarted:    state.VotingStarted,
			VoteBallots:      make(map[string]VoteBallot, len(state.VoteBallots)),
			FinalOutcome:     state.FinalOutcome,
			TotalCost:        state.TotalCost(),
			LogLines:         append([]string(nil), state.LogLines...),
			MasterMap:        copyStringMap(state.Anon.MasterMap),
			ReverseMap:       copyStringMap(state.Anon.ReverseMap),
		}
		for k, v := range state.VoteIntents {
			snap.VoteIntents[k] = v
		}
		for k, v := range state.VoteBallots {
			snap.VoteBallots[k] = v
		}
		state.Mu().RUnlock()
		return PersistResult{Err: session.WriteChatState(snap)}
	}
	return PersistResult{}
}

func copyStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// --- Persist data types ---

// PersistRoundModelData is the payload for PersistRoundModel.
type PersistRoundModelData struct {
	Round     int
	ModelKey  string
	Text      string
	Reasoning string
}

// PersistRoundData is the payload for PersistRound.
type PersistRoundData struct {
	Round   int
	Name    string
	Results map[string]string
}

// PersistRoundSummaryData is the payload for PersistRoundSummary.
type PersistRoundSummaryData struct {
	Round   int
	Summary string
}

// PersistVerdictData is the payload for PersistVerdict.
type PersistVerdictData struct {
	R4           map[string]string
	R5           map[string]string
	TotalCost    float64
	VoteDetails  []string
	VerdictTitle string
	SynthLabel   string
	VoteLabel    string
}

// PersistCostReportData is the payload for PersistCostReport.
type PersistCostReportData struct {
	Report string
}

// PersistKBData is the payload for PersistKnowledgeBase.
type PersistKBData struct {
	Data []byte
}
