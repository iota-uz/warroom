package engine

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/internal/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
	openai "github.com/sashabaranov/go-openai"
)

// DebateState captures the engine's observable state as an immutable snapshot.
// Frontends can call State() once per render cycle instead of many individual accessors.
type DebateState struct {
	Phase          Phase
	Topic          string
	SessionDir     string
	CurrentRound   int
	CurrentModelIx int
	StatusLine     string
	Err            error

	// Cost
	TotalCost        float64
	PromptTokens     int
	CompletionTokens int

	// Round data
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string

	// Activity
	Activities []Activity
	LogLines   []string

	// Discovery
	DiscoveryTurns    int
	MaxDiscoveryTurns int
}

// Options configures an Engine.
type Options struct {
	API           openrouter.OpenRouterAPI
	Format        Format
	PromptBuilder PromptBuilder
	Session       SessionWriter
	SessionLoader SessionLoader
	Tools         ToolRegistry
	Anon          *debate.Anonymizer
	Cost          *openrouter.CostTracker
	CostDetail    *debate.CostTracker
	KB            *debate.KnowledgeBase

	NoDiscovery   bool
	TopicFilePath string
	ResumeSession string
	InitialTopic  string
}

// Engine is the synchronous state machine that owns all debate logic.
// Frontend implementations feed events (Handle* methods) and convert
// returned Actions to their native async mechanism (e.g. tea.Cmd).
type Engine struct {
	// Dependencies
	api      openrouter.OpenRouterAPI
	format   Format
	prompter PromptBuilder
	session  SessionWriter
	loader   SessionLoader
	tools    ToolRegistry

	// Business state
	anon       *debate.Anonymizer
	cost       *openrouter.CostTracker
	costDetail *debate.CostTracker
	kb         *debate.KnowledgeBase

	phase          Phase
	topic          string
	currentRound   int
	currentModelIx int
	roundResults   map[int]map[string]string
	roundSummaries map[int]string
	err            error

	logLines   []string
	activities []Activity
	statusLine string

	// Discovery state
	discoveryMessages []openrouter.DiscoveryMessage
	discoveryTurns    int
	discoveryPending  []openai.ToolCall
	discoveryResults  map[string]string

	// Config
	noDiscovery   bool
	topicFilePath string
	resumeSession string

	// Prompt overrides (for testing)
	SystemPromptFunc func(modelKey string, round int) string
	RoundPromptFunc  func(modelKey string, round int) string
}

const maxDiscoveryTurns = 5

// New creates a new Engine with the given options.
func New(opts Options) *Engine {
	e := &Engine{
		api:            opts.API,
		format:         opts.Format,
		prompter:       opts.PromptBuilder,
		session:        opts.Session,
		loader:         opts.SessionLoader,
		tools:          opts.Tools,
		anon:           opts.Anon,
		cost:           opts.Cost,
		costDetail:     opts.CostDetail,
		kb:             opts.KB,
		phase:          PhaseInit,
		topic:          opts.InitialTopic,
		roundResults:   make(map[int]map[string]string),
		roundSummaries: make(map[int]string),
		statusLine:     "Starting...",
		noDiscovery:    opts.NoDiscovery,
		topicFilePath:  opts.TopicFilePath,
		resumeSession:  opts.ResumeSession,
	}
	if e.format == nil {
		e.format = DefaultFormat{}
	}
	if e.prompter == nil {
		e.prompter = DefaultPromptBuilder{}
	}
	if e.anon == nil {
		e.anon = debate.NewAnonymizer()
	}
	if e.cost == nil {
		e.cost = &openrouter.CostTracker{}
	}
	if e.costDetail == nil {
		e.costDetail = debate.NewCostTracker()
	}
	if e.kb == nil {
		e.kb = debate.NewKnowledgeBase()
	}
	return e
}

// --- State snapshot ---

// State returns an immutable snapshot of the engine's observable state.
func (e *Engine) State() DebateState {
	return DebateState{
		Phase:            e.phase,
		Topic:            e.topic,
		SessionDir:       e.session.Dir(),
		CurrentRound:     e.currentRound,
		CurrentModelIx:   e.currentModelIx,
		StatusLine:       e.statusLine,
		Err:              e.err,
		TotalCost:        e.TotalCost(),
		PromptTokens:     e.PromptTokens(),
		CompletionTokens: e.CompletionTokens(),
		RoundResults:     e.roundResults,
		RoundSummaries:   e.roundSummaries,
		Activities:        e.activities,
		LogLines:          e.logLines,
		DiscoveryTurns:    e.discoveryTurns,
		MaxDiscoveryTurns: maxDiscoveryTurns,
	}
}

// --- Accessors ---

// Accessors used by the TUI view layer.
func (e *Engine) Phase() Phase                       { return e.phase }
func (e *Engine) Topic() string                      { return e.topic }
func (e *Engine) CurrentRound() int                  { return e.currentRound }
func (e *Engine) CurrentModelIx() int                { return e.currentModelIx }
func (e *Engine) Err() error                         { return e.err }
func (e *Engine) LogLines() []string                 { return e.logLines }
func (e *Engine) Activities() []Activity             { return e.activities }
func (e *Engine) StatusLine() string                 { return e.statusLine }
func (e *Engine) Format() Format                     { return e.format }
func (e *Engine) API() openrouter.OpenRouterAPI      { return e.api }

func (e *Engine) TotalCost() float64 {
	if e.costDetail != nil {
		return e.costDetail.TotalCost()
	}
	if e.cost != nil {
		return e.cost.TotalCost()
	}
	return 0
}

func (e *Engine) ModelCost(key string) float64 {
	if e.costDetail == nil {
		return 0
	}
	return e.costDetail.ModelCost(key)
}

func (e *Engine) PromptTokens() int {
	if e.cost == nil {
		return 0
	}
	return e.cost.PromptTokens
}

func (e *Engine) CompletionTokens() int {
	if e.cost == nil {
		return 0
	}
	return e.cost.CompletionTokens
}

func (e *Engine) GetCodename(realName string) string {
	if e.anon == nil {
		return realName
	}
	return e.anon.GetCodename(realName)
}

// Mutators used by cmd/main.go and tests.
func (e *Engine) SetAPI(api openrouter.OpenRouterAPI)   { e.api = api }
func (e *Engine) SetSessionLoader(loader SessionLoader) { e.loader = loader }

// SetDiscoveryResult stores a result for a discovery tool call.
func (e *Engine) SetDiscoveryResult(toolID, result string) {
	if e.discoveryResults == nil {
		e.discoveryResults = make(map[string]string)
	}
	e.discoveryResults[toolID] = result
}

// --- Logging helpers ---

func (e *Engine) log(s string) {
	e.logLines = append(e.logLines, s)
}

func (e *Engine) addActivity(entry Activity) {
	e.activities = append(e.activities, entry)
}

func (e *Engine) addSystemActivity(label string) {
	e.addActivity(Activity{IsSystem: true, Label: label})
}

func (e *Engine) addModelActivity(round int, modelKey, content, status string) {
	excerpt := firstLine(content, 60)
	entry := Activity{
		Round:     round,
		ModelKey:  modelKey,
		CharCount: len(content),
		Excerpt:   excerpt,
		Status:    status,
	}
	if n := len(e.activities); n > 0 {
		last := &e.activities[n-1]
		if last.ModelKey == modelKey && last.Round == round && last.Status == "calling" {
			*last = entry
			return
		}
	}
	e.addActivity(entry)
}

// --- Event handlers ---

func (e *Engine) Init(hasAPIKey bool) Action {
	if !hasAPIKey {
		e.phase = PhaseAPIKeySetup
		e.statusLine = "OpenRouter API key not set. Enter key below (stored in macOS Keychain):"
		return NoneAction{}
	}
	e.log("Key: (set)")
	e.log("Models: " + strings.Join(e.modelKeys(), ", "))
	e.log("Moderator: " + e.format.ModeratorModelID())
	return e.startPhase()
}

func (e *Engine) HandleAPIKeySet() Action {
	e.log("API key stored in Keychain.")
	e.phase = PhaseInit
	e.statusLine = "Starting..."
	return NoneAction{} // TUI should call Init again with hasAPIKey=true
}

func (e *Engine) startPhase() Action {
	switch e.phase {
	case PhaseInit:
		if e.resumeSession != "" {
			e.phase = PhaseResumeLoad
			e.statusLine = "Loading session to resume..."
			return LoadSessionAction{SessionID: e.resumeSession, Loader: e.loader}
		}
		if e.topicFilePath != "" {
			e.phase = PhaseLoadingTopic
			e.statusLine = "Loading topic from file..."
			return LoadTopicFileAction{FilePath: e.topicFilePath}
		}
		if e.topic != "" {
			e.log("Topic: " + trunc(e.topic, 80))
			if e.noDiscovery {
				return e.startSmokeTest()
			}
			e.phase = PhaseDiscovery
			e.statusLine = "Opus interviewing..."
			return e.discoveryStart(e.topic)
		}
		e.phase = PhaseTopicInput
		e.statusLine = "Enter your mission or topic for the debate:"
		return NoneAction{}

	case PhaseSmokeTest:
		return e.smokeTest()
	case PhaseRound:
		return e.runCurrentModel()
	default:
		return NoneAction{}
	}
}

func (e *Engine) startSmokeTest() Action {
	if err := e.ensureSessionDir(); err != nil {
		return e.setError(err)
	}
	e.phase = PhaseSmokeTest
	e.statusLine = "Running smoke test..."
	return e.smokeTest()
}

func (e *Engine) smokeTest() Action {
	msgs := []openrouter.Message{{Role: "user", Content: "Reply with exactly: OK"}}
	return CallAPIAction{ModelKey: "opus", Messages: msgs, MaxTokens: 10, API: e.api}
}

func (e *Engine) HandleTopicInput(topic string) Action {
	e.topic = topic
	e.log("Topic: " + trunc(e.topic, 80))
	if e.noDiscovery {
		return e.startSmokeTest()
	}
	e.phase = PhaseDiscovery
	e.statusLine = "Opus interviewing..."
	return e.discoveryStart(e.topic)
}

func (e *Engine) HandleTopicLoaded(topic string, err error) Action {
	if err != nil {
		e.log("Load topic file: " + err.Error())
		return e.setError(err)
	}
	e.topic = topic
	e.log("Topic loaded from file: " + trunc(e.topic, 80))
	if e.noDiscovery {
		return e.startSmokeTest()
	}
	e.phase = PhaseDiscovery
	e.statusLine = "Opus interviewing..."
	return e.discoveryStart(e.topic)
}

func (e *Engine) HandleSessionLoaded(sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) Action {
	if err != nil {
		e.log("Resume load: " + err.Error())
		return e.setError(err)
	}
	if rw, ok := e.session.(ResumableSessionWriter); ok {
		rw.SetDir(sessionDir)
	}
	e.topic = topic
	if len(masterMap) > 0 {
		e.anon.MasterMap = masterMap
		e.anon.ReverseMap = reverseMap
	}
	e.roundResults = history
	e.roundSummaries = summaries
	e.currentRound = resumeRound
	e.log("Resumed session: " + sessionDir)
	if resumeRound >= 6 {
		e.phase = PhaseComplete
		e.statusLine = "Session already complete."
		return NoneAction{}
	}
	existingResults := e.roundResults[e.currentRound]
	if existingResults == nil {
		e.roundResults[e.currentRound] = make(map[string]string)
		e.currentModelIx = 0
	} else {
		e.currentModelIx = len(existingResults)
	}
	e.phase = PhaseRound
	e.statusLine = fmt.Sprintf("Round %d — %s (resumed)", e.currentRound, e.format.RoundName(e.currentRound))
	return e.runCurrentModel()
}

func (e *Engine) HandleAPIResult(modelKey, content string, promptTok, completeTok int, apiErr error) Action {
	if apiErr != nil {
		if e.phase == PhaseRound {
			return e.handleRoundError(modelKey, apiErr)
		}
		e.log("API error: " + apiErr.Error())
		return e.setError(apiErr)
	}
	e.cost.Record(promptTok, completeTok)
	if e.costDetail != nil && e.phase == PhaseRound {
		e.costDetail.Record(e.currentRound, modelKey, promptTok, completeTok)
	}
	e.log(fmt.Sprintf("%s: %d chars", modelKey, len(content)))
	if e.phase == PhaseRound {
		e.addModelActivity(e.currentRound, modelKey, content, "done")
	}

	switch e.phase {
	case PhaseSmokeTest:
		return e.handleSmokeTestDone()
	case PhaseRound:
		return e.handleRoundModelDone(modelKey, content)
	}
	return NoneAction{}
}

func (e *Engine) handleSmokeTestDone() Action {
	e.log("Smoke test OK.")
	e.addSystemActivity("Smoke test OK")

	if err := e.session.WriteTopic(e.topic); err != nil {
		e.log("Write topic: " + err.Error())
		return e.setError(err)
	}
	e.anon.Assign(e.format.DebaterKeys())
	if err := e.session.WriteAnonymization(e.anon.MasterMap, e.anon.ReverseMap, e.anon.GetMappingText()); err != nil {
		e.log("Write anonymization: " + err.Error())
		return e.setError(err)
	}
	e.log("Anonymization assigned.")
	e.phase = PhaseRound
	e.currentRound = 0
	e.currentModelIx = 0
	e.roundResults[0] = make(map[string]string)
	e.statusLine = fmt.Sprintf("Round 0 — %s", e.format.RoundName(0))
	return e.runCurrentModel()
}

func (e *Engine) handleRoundModelDone(modelKey, content string) Action {
	order := e.format.SpeakingOrder(e.currentRound)
	e.roundResults[e.currentRound][modelKey] = content

	if err := e.session.WriteRoundModel(e.currentRound, modelKey, content, ""); err != nil {
		e.log("Write round model: " + err.Error())
		return e.setError(err)
	}
	e.currentModelIx++
	if e.currentModelIx >= len(order) {
		return e.finalizeRoundAndAdvance()
	}
	e.statusLine = fmt.Sprintf("Round %d — %s", e.currentRound, order[e.currentModelIx])
	return e.runCurrentModel()
}

func (e *Engine) handleRoundError(modelKey string, apiErr error) Action {
	order := e.format.SpeakingOrder(e.currentRound)
	if modelKey == "" && e.currentModelIx < len(order) {
		modelKey = order[e.currentModelIx]
	}
	if modelKey == "" {
		e.log("API error (missing model key): " + apiErr.Error())
		return e.setError(apiErr)
	}
	placeholder := "[MODEL ERROR] " + apiErr.Error()
	e.log("API error (continuing): " + modelKey + ": " + apiErr.Error())
	e.addModelActivity(e.currentRound, modelKey, apiErr.Error(), "error")
	e.roundResults[e.currentRound][modelKey] = placeholder

	if err := e.session.WriteRoundModel(e.currentRound, modelKey, placeholder, ""); err != nil {
		e.log("Write round model: " + err.Error())
		return e.setError(err)
	}
	e.currentModelIx++
	if e.currentModelIx >= len(order) {
		return e.finalizeRoundAndAdvance()
	}
	e.statusLine = fmt.Sprintf("Round %d — %s", e.currentRound, order[e.currentModelIx])
	return e.runCurrentModel()
}

func (e *Engine) runCurrentModel() Action {
	order := e.format.SpeakingOrder(e.currentRound)
	if e.currentModelIx >= len(order) {
		return NoneAction{}
	}
	modelKey := order[e.currentModelIx]
	e.addModelActivity(e.currentRound, modelKey, "", "calling")
	e.statusLine = fmt.Sprintf("Round %d — %s — %s (%d/%d)",
		e.currentRound, e.format.RoundName(e.currentRound),
		modelKey, e.currentModelIx+1, len(order))

	var sys, user string
	if e.SystemPromptFunc != nil {
		sys = e.SystemPromptFunc(modelKey, e.currentRound)
	} else {
		sys = e.prompter.SystemPrompt(modelKey, e.currentRound, e.promptContext())
	}
	if e.RoundPromptFunc != nil {
		user = e.RoundPromptFunc(modelKey, e.currentRound)
	} else {
		user = e.prompter.RoundPrompt(modelKey, e.currentRound, e.promptContext())
	}

	msgs := []openrouter.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}
	maxTok := e.format.MaxTokens(e.currentRound)

	if e.tools != nil && e.format.UseTools(e.currentRound) {
		e.tools.PrepareForRound(e.currentRound, e.roundResults)
		return CallWithToolsAction{
			ModelKey:    modelKey,
			Messages:    msgs,
			MaxTokens:   maxTok,
			Round:       e.currentRound,
			API:         e.api,
			Executor:    e.tools.Executor(),
			CostTracker: e.costDetail,
		}
	}
	return CallAPIAction{ModelKey: modelKey, Messages: msgs, MaxTokens: maxTok, API: e.api}
}

func (e *Engine) finalizeRoundAndAdvance() Action {
	topic := e.topic
	if topic == "" {
		topic = "(default)"
	}
	if err := e.session.WriteRound(e.currentRound, e.format.RoundName(e.currentRound), topic, e.roundResults[e.currentRound], e.speakingOrderByRound()); err != nil {
		e.log("Write round: " + err.Error())
		return e.setError(err)
	}
	e.log(fmt.Sprintf("Round %d complete.", e.currentRound))

	if e.currentRound >= e.format.RoundCount()-1 {
		return e.finishDebate()
	}
	e.phase = PhaseRoundSummary
	e.statusLine = fmt.Sprintf("Generating round %d summary...", e.currentRound)
	order := e.format.SpeakingOrder(e.currentRound)
	msgs := e.prompter.SummaryMessages(e.currentRound, e.roundResults[e.currentRound], order)
	return SummarizeRoundAction{
		Round:     e.currentRound,
		Messages:  toORMessages(msgs),
		MaxTokens: 5000,
		API:       e.api,
	}
}

func (e *Engine) finishDebate() Action {
	lastRound := e.format.RoundCount() - 1
	r4 := e.roundResults[lastRound-1] // synthesis round
	r5 := e.roundResults[lastRound]   // vote round
	// Clean garbage synthesis outputs in R4 before writing verdict (same as TUI).
	r4Clean := make(map[string]string, len(r4))
	for name, resp := range r4 {
		if debate.IsSynthesisGarbage(resp) {
			e.log(fmt.Sprintf("SYNTHESIS GARBAGE: %s R4 output replaced with placeholder", name))
			r4Clean[name] = fmt.Sprintf("[SYNTHESIS FAILED — %s produced malformed output. See debug logs for details.]", strings.ToUpper(name))
		} else {
			r4Clean[name] = resp
		}
	}
	yes, no, details := session.VoteTally(r5)
	voteLines := []string{
		fmt.Sprintf("**YES weight: %.0f** | **NO weight: %.0f**", yes, no),
	}
	if yes+no > 0 {
		voteLines = append(voteLines, fmt.Sprintf("**Approval: %.1f%%**", yes/(yes+no)*100))
	}
	voteLines = append(voteLines, "### Vote Details:")
	voteLines = append(voteLines, details...)
	totalCost := e.TotalCost()

	if err := e.session.WriteVerdict(e.topic, e.anon.GetMappingText(), r4Clean, r5, totalCost, voteLines, e.format.VerdictTitle(), e.format.VerdictSynthesisLabel(), e.format.VerdictVoteLabel()); err != nil {
		e.log("Write verdict: " + err.Error())
		return e.setError(err)
	}
	if e.costDetail != nil {
		if err := e.session.WriteCostReport(e.costDetail.GenerateReport()); err != nil {
			e.log("Write cost report: " + err.Error())
			return e.setError(err)
		}
	}
	if e.kb != nil {
		kbJSON, _ := e.kb.ToJSON()
		if err := e.session.WriteKnowledgeBase(kbJSON); err != nil {
			e.log("Write knowledge base: " + err.Error())
			return e.setError(err)
		}
	}
	e.phase = PhaseComplete
	e.statusLine = "Debate complete."
	e.log(fmt.Sprintf("Total cost: $%.4f", totalCost))
	return NoneAction{}
}

func (e *Engine) HandleSummaryDone(round int, summary string, err error) Action {
	if err != nil {
		e.log("Summary error: " + err.Error())
	} else {
		e.roundSummaries[round] = summary
		if wErr := e.session.WriteRoundSummary(round, summary); wErr != nil {
			e.log("Write summary: " + wErr.Error())
			return e.setError(wErr)
		}
		e.log(fmt.Sprintf("Round %d summary saved.", round))
		e.addSystemActivity(fmt.Sprintf("Round %d summary saved", round))
	}
	e.phase = PhaseRoundAutoMod
	e.statusLine = fmt.Sprintf("Auto-moderator for round %d...", round)
	order := e.format.SpeakingOrder(round)
	msgs := e.prompter.AutoModMessages(round, e.roundResults[round], order)
	return RunAutoModAction{
		Round:     round,
		Messages:  toORMessages(msgs),
		MaxTokens: 500,
		API:       e.api,
	}
}

func (e *Engine) HandleAutoModDone(round int, note string, err error) Action {
	if err != nil {
		e.log("Auto-mod error: " + err.Error())
	} else if note != "" {
		e.log("Auto-mod: " + trunc(note, 80))
	}
	e.currentRound++
	e.currentModelIx = 0
	e.roundResults[e.currentRound] = make(map[string]string)
	e.phase = PhaseRound
	e.statusLine = fmt.Sprintf("Round %d — %s", e.currentRound, e.format.RoundName(e.currentRound))
	return e.runCurrentModel()
}

// --- Discovery ---

func (e *Engine) discoveryStart(seedTopic string) Action {
	firstMsg := e.prompter.DiscoveryFirstMessage(seedTopic)
	sys := e.prompter.DiscoverySystemPrompt()
	e.discoveryMessages = openrouter.NewDiscoveryMessages(sys, firstMsg)
	e.discoveryTurns = 0
	e.addModelActivity(-1, "opus", "", "calling")
	return CallDiscoveryAction{
		Messages:  e.discoveryMessages,
		Tools:     openrouter.DiscoveryTools,
		MaxTokens: 2000,
		API:       e.api,
	}
}

func (e *Engine) HandleDiscoveryResult(content string, toolCalls []openai.ToolCall, promptTok, completeTok int, err error) Action {
	if err != nil {
		e.log("Discovery error: " + err.Error())
		return e.setError(err)
	}
	e.cost.Record(promptTok, completeTok)
	if e.costDetail != nil {
		e.costDetail.Record(0, "opus", promptTok, completeTok)
	}
	e.addModelActivity(-1, "opus", content, "done")
	if len(toolCalls) > 0 {
		e.discoveryPending = toolCalls
		e.discoveryResults = make(map[string]string)
		return e.dispatchDiscoveryTools()
	}
	// No tool calls — implicit termination
	return e.finishDiscovery(content)
}

func (e *Engine) dispatchDiscoveryTools() Action {
	var askAction *AskUserAction
	for _, tc := range e.discoveryPending {
		switch tc.Function.Name {
		case "ask_user":
			// Count questions for logging (minimal parse)
			var raw struct {
				Questions []json.RawMessage `json:"questions"`
			}
			qCount := 0
			if json.Unmarshal([]byte(tc.Function.Arguments), &raw) == nil {
				qCount = len(raw.Questions)
			}
			e.phase = PhaseAskUser
			e.statusLine = "Opus has questions for you..."
			e.log(fmt.Sprintf("Opus asked %d question(s) (turn %d/%d)", qCount, e.discoveryTurns+1, maxDiscoveryTurns))
			e.addSystemActivity(fmt.Sprintf("Opus asked %d question(s) — turn %d/%d", qCount, e.discoveryTurns+1, maxDiscoveryTurns))
			askAction = &AskUserAction{
				ToolCallID: tc.ID,
				ArgsJSON:   tc.Function.Arguments,
			}
		case "update_topic":
			e.discoveryResults[tc.ID] = e.executeUpdateTopic(tc.Function.Arguments)
		default:
			e.discoveryResults[tc.ID] = "Tool not supported during discovery: " + tc.Function.Name
		}
	}
	if askAction != nil {
		if e.allDiscoveryResultsReady() {
			return e.continueDiscoveryLoop()
		}
		return *askAction
	}
	if e.allDiscoveryResultsReady() {
		return e.continueDiscoveryLoop()
	}
	return NoneAction{}
}

func (e *Engine) HandleUserAnswer(toolID string, answer string, cancelled bool) Action {
	if cancelled {
		e.log("Discovery cancelled by user.")
		e.discoveryPending = nil
		e.discoveryResults = nil
		e.phase = PhaseDiscovery
		e.statusLine = "Discovery cancelled. Using topic as-is."
		if e.topic == "" {
			e.topic = "(default)"
		}
		e.log("Brief locked (fallback). Starting debate.")
		return e.startSmokeTest()
	}
	e.log("User answered: " + trunc(answer, 80))
	e.discoveryResults[toolID] = answer
	if e.allDiscoveryResultsReady() {
		return e.continueDiscoveryLoop()
	}
	return NoneAction{}
}

func (e *Engine) executeUpdateTopic(argsJSON string) string {
	var args struct {
		OldText string `json:"old_text"`
		NewText string `json:"new_text"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "Error parsing update_topic arguments: " + err.Error()
	}
	if args.OldText == "" {
		e.topic = args.NewText
		e.log("Topic set (" + fmt.Sprintf("%d", len(args.NewText)) + " chars)")
		e.addSystemActivity(fmt.Sprintf("Topic updated (%d chars)", len(args.NewText)))
		return "Topic updated successfully."
	}
	if !strings.Contains(e.topic, args.OldText) {
		return "old_text not found in current brief. Current brief:\n\n" + e.topic
	}
	e.topic = strings.Replace(e.topic, args.OldText, args.NewText, 1)
	e.log("Topic edited (" + fmt.Sprintf("%d", len(e.topic)) + " chars)")
	e.addSystemActivity(fmt.Sprintf("Topic updated (%d chars)", len(e.topic)))
	return "Topic updated successfully."
}

func (e *Engine) allDiscoveryResultsReady() bool {
	for _, tc := range e.discoveryPending {
		if _, ok := e.discoveryResults[tc.ID]; !ok {
			return false
		}
	}
	return true
}

func (e *Engine) continueDiscoveryLoop() Action {
	e.discoveryMessages = openrouter.AppendToolResult(
		e.discoveryMessages,
		"",
		e.discoveryPending,
		e.discoveryResults,
	)
	e.discoveryPending = nil
	e.discoveryResults = nil
	e.discoveryTurns++

	if e.discoveryTurns >= maxDiscoveryTurns {
		e.log("Discovery turn cap reached. Finalizing brief...")
		e.discoveryMessages = append(e.discoveryMessages, openrouter.DiscoveryMessage{
			Role:    "user",
			Content: "You've gathered enough information. Call update_topic now with the final debate brief, then stop.",
		})
		e.phase = PhaseDiscovery
		e.statusLine = "Opus finalizing brief..."
		e.addModelActivity(-1, "opus", "", "calling")
		return CallDiscoveryAction{
			Messages:  e.discoveryMessages,
			Tools:     nil,
			MaxTokens: 3000,
			API:       e.api,
		}
	}
	e.phase = PhaseDiscovery
	e.statusLine = "Opus thinking..."
	e.addModelActivity(-1, "opus", "", "calling")
	return CallDiscoveryAction{
		Messages:  e.discoveryMessages,
		Tools:     openrouter.DiscoveryTools,
		MaxTokens: 2000,
		API:       e.api,
	}
}

func (e *Engine) finishDiscovery(content string) Action {
	if e.topic == "" {
		e.topic = strings.TrimSpace(content)
	}
	e.log("Brief locked. Starting debate.")
	e.addSystemActivity("Brief locked. Starting debate.")
	return e.startSmokeTest()
}

// --- Helpers ---

func (e *Engine) setError(err error) Action {
	e.phase = PhaseError
	e.err = err
	return ErrorAction{Err: err}
}

func (e *Engine) ensureSessionDir() error {
	_, err := e.session.EnsureDir()
	if err != nil {
		e.log("Session dir: " + err.Error())
	} else {
		e.log("Session: " + e.session.Dir())
	}
	return err
}

func (e *Engine) promptContext() PromptContext {
	return PromptContext{
		Topic:          e.topic,
		CurrentModelIx: e.currentModelIx,
		RoundResults:   e.roundResults,
		RoundSummaries: e.roundSummaries,
		Codenames:      e.anon.MasterMap,
		Structure:      e.format,
	}
}

func (e *Engine) modelKeys() []string {
	keys := e.format.DebaterKeys()
	result := make([]string, len(keys))
	copy(result, keys)
	return result
}

// speakingOrderByRound builds the full speaking order matrix from the Format.
func (e *Engine) speakingOrderByRound() [][]string {
	n := e.format.RoundCount()
	orders := make([][]string, n)
	for i := 0; i < n; i++ {
		orders[i] = e.format.SpeakingOrder(i)
	}
	return orders
}

// toORMessages converts engine Messages to openrouter Messages.
func toORMessages(msgs []Message) []openrouter.Message {
	out := make([]openrouter.Message, len(msgs))
	for i, m := range msgs {
		out[i] = openrouter.Message{Role: m.Role, Content: m.Content}
	}
	return out
}

func firstLine(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if maxLen <= 0 {
		return ""
	}
	if maxLen <= 3 {
		if len(s) > maxLen {
			return strings.Repeat(".", maxLen)
		}
		return s
	}
	if len(s) > maxLen {
		s = s[:maxLen-3] + "..."
	}
	return s
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
