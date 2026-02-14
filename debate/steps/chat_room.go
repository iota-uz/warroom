package steps

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/iota-uz/warroom/debate"
)

const (
	maxRoomToolCalls = 3
	maxRoomToolIters = 3
)

type roomSub int

const (
	roomWaitModel roomSub = iota
	roomWaitAsk
	roomWaitPersist
	roomWaitVoteBatch
)

// ChatRoomConfig configures the single-room debate.
type ChatRoomConfig struct {
	Agents         *debate.AgentSet
	Prompter       debate.PromptBuilder
	ToolSchemas    []debate.ToolSchema
	ContextWindow  int
	DefaultMaxTurn int
}

// ChatRoomStep implements the single-room debate engine.
type ChatRoomStep struct {
	cfg ChatRoomConfig

	order []string // real model keys

	sub roomSub

	workingMessages []debate.Message
	workingModelKey string
	workingAlias    string
	workingIter     int
	pendingAskID    string

	postPersist debate.Action
}

func NewChatRoom(cfg ChatRoomConfig) *ChatRoomStep {
	if cfg.ContextWindow <= 0 {
		cfg.ContextWindow = 36
	}
	if cfg.DefaultMaxTurn <= 0 {
		cfg.DefaultMaxTurn = 16000
	}
	return &ChatRoomStep{cfg: cfg}
}

func (s *ChatRoomStep) Name() string { return "chat-room" }

func (s *ChatRoomStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseChatRoom
	state.StatusLine = "Starting chat room..."
	if state.Topic == "" {
		state.Topic = "(no topic provided)"
	}

	if s.cfg.Agents == nil || len(s.cfg.Agents.Debaters) == 0 {
		state.SetError(fmt.Errorf("chat-room: missing agents"))
		return debate.ErrorAction{Err: state.Err}
	}
	s.order = s.cfg.Agents.DebaterKeys()
	state.Anon.Assign(s.order)

	if len(state.Transcript) == 0 {
		state.AddTranscript(debate.TranscriptEvent{
			Turn:      0,
			Role:      debate.TranscriptRoleSystem,
			Actor:     "system",
			Content:   "Chat room started.",
			CreatedAt: time.Now().UTC(),
		})
	}

	return s.persistThen(s.startNextTurn(state))
}

func (s *ChatRoomStep) Handle(state *debate.State, result debate.Result) debate.Action {
	switch r := result.(type) {
	case debate.PersistResult:
		if r.Err != nil {
			state.Log("persist warning: " + r.Err.Error())
		}
		next := s.postPersist
		s.postPersist = nil
		if next == nil {
			return debate.NoneAction{}
		}
		switch next.(type) {
		case debate.CallModelTurnAction:
			s.sub = roomWaitModel
		case debate.BatchAction:
			s.sub = roomWaitVoteBatch
		}
		return next

	case debate.ForceVoteResult:
		state.ForceVote = true
		state.AddTranscript(debate.TranscriptEvent{
			Turn:    state.CurrentTurn,
			Role:    debate.TranscriptRoleSystem,
			Actor:   "operator",
			Content: "Operator forced final vote.",
		})
		state.AddSystemActivity("Operator forced final vote")
		if state.Phase == debate.PhaseAskUser {
			state.Phase = debate.PhaseChatRoom
			return s.persistThen(s.startVoting(state))
		}
		return debate.NoneAction{}

	case debate.UserAnswerResult:
		if s.sub != roomWaitAsk {
			state.SetError(errUnexpectedResult("ChatRoomStep(UserAnswer)", result))
			return debate.ErrorAction{Err: state.Err}
		}
		answer := strings.TrimSpace(r.Answer)
		if r.Cancelled || answer == "" {
			answer = "Operator cancelled."
		}
		state.AddTranscript(debate.TranscriptEvent{
			Turn:       state.CurrentTurn,
			Role:       debate.TranscriptRoleUser,
			Actor:      "operator",
			Content:    answer,
			ToolName:   "ask_user",
			ToolCallID: s.pendingAskID,
		})
		s.workingMessages = append(s.workingMessages, debate.Message{
			Role:       "tool",
			Content:    answer,
			ToolCallID: s.pendingAskID,
		})
		s.sub = roomWaitModel
		state.Phase = debate.PhaseChatRoom
		state.StatusLine = fmt.Sprintf("Turn %d — %s", state.CurrentTurn+1, s.workingAlias)
		return s.callCurrentModel(state)

	case debate.OperatorMessageResult:
		msg := strings.TrimSpace(r.Message)
		if msg == "" {
			return debate.NoneAction{}
		}
		state.AddTranscript(debate.TranscriptEvent{
			Turn:    state.CurrentTurn,
			Role:    debate.TranscriptRoleUser,
			Actor:   "operator",
			Content: msg,
		})
		state.AddSystemActivity("Operator: " + debate.Trunc(msg, 120))
		// Keep waiting for the current sub-state; this is an injected note for future turns.
		return s.persistThen(debate.NoneAction{})

	case debate.LLMWithToolsResult:
		if s.sub != roomWaitModel {
			state.SetError(errUnexpectedResult("ChatRoomStep(LLMWithTools)", result))
			return debate.ErrorAction{Err: state.Err}
		}
		return s.handleModelResult(state, r)

	case debate.BatchResult:
		if s.sub != roomWaitVoteBatch {
			state.SetError(errUnexpectedResult("ChatRoomStep(Batch)", result))
			return debate.ErrorAction{Err: state.Err}
		}
		return s.handleVoteResults(state, r)

	default:
		state.SetError(errUnexpectedResult("ChatRoomStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
}

func (s *ChatRoomStep) startNextTurn(state *debate.State) debate.Action {
	if state.ForceVote || len(state.VoteIntents) >= len(s.order) {
		return s.startVoting(state)
	}

	ix := state.CurrentSpeakerIx % len(s.order)
	modelKey := s.order[ix]
	alias := state.Anon.GetCodename(modelKey)
	state.CurrentSpeaker = alias
	state.StatusLine = fmt.Sprintf("Turn %d — %s", state.CurrentTurn+1, alias)
	state.Phase = debate.PhaseChatRoom

	ctx := debate.RoomPromptContext{
		Topic:        state.Topic,
		AnchorText:   state.AnchorText(),
		RecentEvents: tailEvents(state.Transcript, s.cfg.ContextWindow),
		Turn:         state.CurrentTurn,
		SpeakerAlias: alias,
		VoteIntents:  activeVoteIntents(state.VoteIntents),
		ForceVote:    state.ForceVote,
	}
	s.workingModelKey = modelKey
	s.workingAlias = alias
	s.workingIter = 0
	s.pendingAskID = ""
	s.workingMessages = []debate.Message{
		{Role: "system", Content: s.cfg.Prompter.RoomSystemPrompt(modelKey, alias, state.Topic)},
		{Role: "user", Content: s.cfg.Prompter.RoomUserPrompt(modelKey, ctx)},
	}
	s.sub = roomWaitModel
	state.AddModelActivity(state.CurrentTurn, alias, "", "calling")
	return s.callCurrentModel(state)
}

func (s *ChatRoomStep) callCurrentModel(state *debate.State) debate.Action {
	maxTokens := s.cfg.DefaultMaxTurn
	if s.cfg.Agents != nil {
		maxTokens = s.cfg.Agents.MaxTokens(0)
	}
	return debate.CallModelTurnAction{
		ModelID:   s.cfg.Agents.ModelID(s.workingModelKey),
		Messages:  s.workingMessages,
		MaxTokens: maxTokens,
		Tools:     s.cfg.ToolSchemas,
		Tag:       s.workingModelKey,
	}
}

func (s *ChatRoomStep) handleModelResult(state *debate.State, r debate.LLMWithToolsResult) debate.Action {
	alias := s.workingAlias
	if r.Err != nil {
		state.AddModelActivity(state.CurrentTurn, alias, r.Err.Error(), "error")
		state.Log(fmt.Sprintf("turn %d %s error: %v", state.CurrentTurn, alias, r.Err))
		return s.completeTurn(state)
	}

	state.Cost.Record(0, s.workingModelKey, r.PromptTokens, r.CompletionTokens)
	if strings.TrimSpace(r.Content) != "" {
		state.AddTranscript(debate.TranscriptEvent{
			Turn:    state.CurrentTurn,
			Role:    debate.TranscriptRoleAgent,
			Actor:   alias,
			Content: r.Content,
		})
		state.AddModelActivity(state.CurrentTurn, alias, r.Content, "done")
	}

	s.workingMessages = append(s.workingMessages, debate.Message{
		Role:      "assistant",
		Content:   r.Content,
		ToolCalls: r.ToolCalls,
	})

	if len(r.ToolCalls) == 0 || s.workingIter >= maxRoomToolIters {
		return s.completeTurn(state)
	}

	toolCalls := r.ToolCalls
	if len(toolCalls) > maxRoomToolCalls {
		toolCalls = toolCalls[:maxRoomToolCalls]
	}

	for _, tc := range toolCalls {
		out, askAction, err := s.executeTool(state, alias, tc)
		if err != nil {
			out = "Error: " + err.Error()
		}
		if askAction != nil {
			state.Phase = debate.PhaseAskUser
			state.StatusLine = fmt.Sprintf("%s asked the operator a question", alias)
			s.pendingAskID = tc.ID
			s.sub = roomWaitAsk
			return *askAction
		}
		s.workingMessages = append(s.workingMessages, debate.Message{
			Role:       "tool",
			Content:    out,
			ToolCallID: tc.ID,
		})
	}

	s.workingIter++
	state.AddModelActivity(state.CurrentTurn, alias, "", "calling")
	return s.callCurrentModel(state)
}

func (s *ChatRoomStep) executeTool(state *debate.State, alias string, tc debate.ToolCall) (string, *debate.AskUserAction, error) {
	switch tc.Name {
	case "ask_user":
		state.AddTranscript(debate.TranscriptEvent{
			Turn:       state.CurrentTurn,
			Role:       debate.TranscriptRoleTool,
			Actor:      alias,
			Content:    tc.Arguments,
			ToolName:   "ask_user",
			ToolCallID: tc.ID,
		})
		return "", &debate.AskUserAction{ToolCallID: tc.ID, ArgsJSON: tc.Arguments}, nil

	case "calculate":
		var args struct {
			Expression string `json:"expression"`
		}
		if err := json.Unmarshal([]byte(tc.Arguments), &args); err != nil {
			return "", nil, fmt.Errorf("calculate args: %w", err)
		}
		v, err := debate.EvaluateExpression(args.Expression)
		if err != nil {
			return "", nil, err
		}
		out := strconv.FormatFloat(v, 'f', -1, 64)
		state.AddTranscript(debate.TranscriptEvent{
			Turn:       state.CurrentTurn,
			Role:       debate.TranscriptRoleTool,
			Actor:      alias,
			Content:    out,
			ToolName:   "calculate",
			ToolCallID: tc.ID,
		})
		return out, nil, nil

	case "transcript_search":
		out, err := searchTranscript(state, tc.Arguments)
		if err != nil {
			return "", nil, err
		}
		state.AddTranscript(debate.TranscriptEvent{
			Turn:       state.CurrentTurn,
			Role:       debate.TranscriptRoleTool,
			Actor:      alias,
			Content:    out,
			ToolName:   "transcript_search",
			ToolCallID: tc.ID,
		})
		return out, nil, nil

	case "start_vote":
		state.VoteIntents[alias] = true
		state.AddTranscript(debate.TranscriptEvent{
			Turn:       state.CurrentTurn,
			Role:       debate.TranscriptRoleTool,
			Actor:      alias,
			Content:    alias + " signaled readiness to vote.",
			ToolName:   "start_vote",
			ToolCallID: tc.ID,
		})
		out := fmt.Sprintf("Recorded start_vote from %s (%d/%d).", alias, len(state.VoteIntents), len(s.order))
		return out, nil, nil

	default:
		return "", nil, fmt.Errorf("unsupported tool: %s", tc.Name)
	}
}

func (s *ChatRoomStep) completeTurn(state *debate.State) debate.Action {
	state.CurrentTurn++
	state.CurrentSpeakerIx = (state.CurrentSpeakerIx + 1) % len(s.order)
	next := s.startNextTurn(state)
	return s.persistThen(next)
}

func (s *ChatRoomStep) startVoting(state *debate.State) debate.Action {
	state.Phase = debate.PhaseVoting
	state.VotingStarted = true
	state.StatusLine = "Collecting hidden ballots..."
	state.AddSystemActivity("Voting started")
	state.AddTranscript(debate.TranscriptEvent{
		Turn:    state.CurrentTurn,
		Role:    debate.TranscriptRoleSystem,
		Actor:   "system",
		Content: "Voting started. Ballots are hidden until reveal.",
	})

	ctx := debate.RoomPromptContext{
		Topic:        state.Topic,
		AnchorText:   state.AnchorText(),
		RecentEvents: tailEvents(state.Transcript, s.cfg.ContextWindow),
		Turn:         state.CurrentTurn,
	}

	actions := make([]debate.Action, 0, len(s.order))
	for _, key := range s.order {
		alias := state.Anon.GetCodename(key)
		msgs := s.cfg.Prompter.VotePrompt(key, alias, ctx)
		actions = append(actions, debate.CallLLMAction{
			ModelID:   s.cfg.Agents.ModelID(key),
			Messages:  msgs,
			MaxTokens: 1500,
			Tag:       key,
		})
	}
	s.sub = roomWaitVoteBatch
	return debate.BatchAction{Actions: actions}
}

func (s *ChatRoomStep) handleVoteResults(state *debate.State, r debate.BatchResult) debate.Action {
	yesLabel, noLabel := s.cfg.Prompter.VoteOptions()
	posWeight := 0.0
	negWeight := 0.0

	for i, res := range r.Results {
		alias := state.Anon.GetCodename(s.order[i])
		lr, ok := res.(debate.LLMResult)
		if !ok || lr.Err != nil {
			state.VoteBallots[alias] = debate.VoteBallot{Vote: noLabel, Confidence: 50, Reasoning: "invalid ballot"}
			negWeight += 50
			continue
		}
		state.Cost.Record(0, s.order[i], lr.PromptTokens, lr.CompletionTokens)
		ballot := parseVoteBallot(lr.Content, yesLabel, noLabel)
		state.VoteBallots[alias] = ballot
		if strings.EqualFold(ballot.Vote, yesLabel) {
			posWeight += float64(ballot.Confidence)
		} else {
			negWeight += float64(ballot.Confidence)
		}
		state.AddTranscript(debate.TranscriptEvent{
			Turn:    state.CurrentTurn,
			Role:    debate.TranscriptRoleVote,
			Actor:   alias,
			Content: fmt.Sprintf("%s @ %d", strings.ToUpper(ballot.Vote), ballot.Confidence),
		})
	}

	outcome := noLabel
	if posWeight >= negWeight {
		outcome = yesLabel
	}
	state.FinalOutcome = outcome
	state.Phase = debate.PhaseComplete
	state.StatusLine = "Debate complete."
	state.AddTranscript(debate.TranscriptEvent{
		Turn:    state.CurrentTurn,
		Role:    debate.TranscriptRoleSystem,
		Actor:   "system",
		Content: fmt.Sprintf("Final outcome: %s (%.0f vs %.0f weighted confidence)", outcome, posWeight, negWeight),
	})
	state.AddSystemActivity("Final outcome: " + outcome)
	s.sub = roomWaitPersist
	s.postPersist = debate.DoneAction{}
	return debate.PersistAction{Op: debate.PersistChatState}
}

func (s *ChatRoomStep) persistThen(next debate.Action) debate.Action {
	s.sub = roomWaitPersist
	s.postPersist = next
	return debate.PersistAction{Op: debate.PersistChatState}
}

func tailEvents(events []debate.TranscriptEvent, n int) []debate.TranscriptEvent {
	if n <= 0 || len(events) <= n {
		out := make([]debate.TranscriptEvent, len(events))
		copy(out, events)
		return out
	}
	out := make([]debate.TranscriptEvent, n)
	copy(out, events[len(events)-n:])
	return out
}

func activeVoteIntents(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func searchTranscript(state *debate.State, argsJSON string) (string, error) {
	var args struct {
		Query    string `json:"query"`
		Regex    string `json:"regex"`
		Limit    int    `json:"limit"`
		FromTurn *int   `json:"from_turn"`
		ToTurn   *int   `json:"to_turn"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("transcript_search args: %w", err)
	}
	limit := args.Limit
	if limit <= 0 || limit > 20 {
		limit = 6
	}

	var re *regexp.Regexp
	var err error
	if strings.TrimSpace(args.Regex) != "" {
		re, err = regexp.Compile(args.Regex)
		if err != nil {
			return "", err
		}
	}
	query := strings.ToLower(strings.TrimSpace(args.Query))

	state.Mu().RLock()
	events := make([]debate.TranscriptEvent, len(state.Transcript))
	copy(events, state.Transcript)
	state.Mu().RUnlock()

	var out []string
	for _, ev := range events {
		if args.FromTurn != nil && ev.Turn < *args.FromTurn {
			continue
		}
		if args.ToTurn != nil && ev.Turn > *args.ToTurn {
			continue
		}
		text := ev.Content
		if query != "" && !strings.Contains(strings.ToLower(text), query) {
			if re == nil {
				continue
			}
		}
		if re != nil && !re.MatchString(text) {
			continue
		}
		actor := ev.Actor
		if actor == "" {
			actor = string(ev.Role)
		}
		out = append(out, fmt.Sprintf("[%d] %s: %s", ev.Turn, actor, debate.Trunc(strings.TrimSpace(text), 240)))
		if len(out) >= limit {
			break
		}
	}
	if len(out) == 0 {
		return "No transcript matches found.", nil
	}
	return strings.Join(out, "\n"), nil
}

func parseVoteBallot(raw string, yesLabel string, noLabel string) debate.VoteBallot {
	b := debate.VoteBallot{
		Vote:       noLabel,
		Confidence: 50,
		Reasoning:  strings.TrimSpace(raw),
	}
	var parsed struct {
		Vote       string `json:"vote"`
		Confidence int    `json:"confidence"`
		Reasoning  string `json:"reasoning"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil && strings.TrimSpace(parsed.Vote) != "" {
		b.Vote = strings.ToUpper(strings.TrimSpace(parsed.Vote))
		b.Confidence = parsed.Confidence
		if strings.TrimSpace(parsed.Reasoning) != "" {
			b.Reasoning = parsed.Reasoning
		}
	} else {
		up := strings.ToUpper(raw)
		if strings.Contains(up, strings.ToUpper(yesLabel)) {
			b.Vote = yesLabel
		} else {
			b.Vote = noLabel
		}
	}
	if !strings.EqualFold(b.Vote, yesLabel) && !strings.EqualFold(b.Vote, noLabel) {
		b.Vote = noLabel
	}
	if b.Confidence < 0 {
		b.Confidence = 0
	}
	if b.Confidence > 100 {
		b.Confidence = 100
	}
	if b.Confidence == 0 {
		b.Confidence = 50
	}
	b.Vote = strings.ToUpper(b.Vote)
	return b
}
