package debate

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Phase represents the current stage of a debate.
type Phase string

const (
	PhaseInit         Phase = "init"
	PhaseAPIKeySetup  Phase = "api_key_setup"
	PhaseTopicInput   Phase = "topic_input"
	PhaseResumeLoad   Phase = "resume_loading"
	PhaseLoadingTopic Phase = "loading_topic"
	PhaseChatRoom     Phase = "chat_room"
	PhaseAskUser      Phase = "ask_user"
	PhaseVoting       Phase = "voting"
	// Deprecated legacy phases kept for transitional compatibility.
	PhaseDiscovery    Phase = "discovery"
	PhaseSmokeTest    Phase = "smoke_test"
	PhaseRound        Phase = "round"
	PhaseRoundSummary Phase = "round_summary"
	PhaseRoundAutoMod Phase = "round_automod"
	PhaseComplete     Phase = "complete"
	PhaseError        Phase = "error"
)

// String returns the phase as a string.
func (p Phase) String() string { return string(p) }

// IsTerminal returns true if the phase is a final state (complete or error).
func (p Phase) IsTerminal() bool {
	return p == PhaseComplete || p == PhaseError
}

// Activity is a structured event for the activity feed.
type Activity struct {
	Turn      int
	Round     int // legacy compatibility
	ModelKey  string
	CharCount int
	Excerpt   string // first ~60 chars of response, or tool progress
	Status    string // "done", "calling", "error"
	IsSystem  bool
	Label     string // for system entries
}

// TranscriptRole describes the role of an event in the room transcript.
type TranscriptRole string

const (
	TranscriptRoleSystem TranscriptRole = "system"
	TranscriptRoleUser   TranscriptRole = "user"
	TranscriptRoleAgent  TranscriptRole = "agent"
	TranscriptRoleTool   TranscriptRole = "tool"
	TranscriptRoleVote   TranscriptRole = "vote"
)

// TranscriptEvent is one append-only chat room event.
type TranscriptEvent struct {
	ID         string         `json:"id"`
	Turn       int            `json:"turn"`
	Role       TranscriptRole `json:"role"`
	Actor      string         `json:"actor,omitempty"`       // pseudonym or "operator"/"system"
	Content    string         `json:"content,omitempty"`     // user/agent/system text
	ToolName   string         `json:"toolName,omitempty"`    // for tool/vote-intent events
	ToolCallID string         `json:"toolCallID,omitempty"`  // tool-call correlation
	CreatedAt  time.Time      `json:"createdAt"`
}

// AnchorNotes are deterministic engine-maintained notes for drift control.
type AnchorNotes struct {
	Topic              string   `json:"topic"`
	LatestUserInputs   []string `json:"latestUserInputs,omitempty"`
	OpenQuestions      []string `json:"openQuestions,omitempty"`
	RecentDecisions    []string `json:"recentDecisions,omitempty"`
	VoteIntentActors   []string `json:"voteIntentActors,omitempty"`
	ForcedVoteByUser   bool     `json:"forcedVoteByUser,omitempty"`
	LastUpdatedTurn    int      `json:"lastUpdatedTurn"`
}

// VoteBallot is one model's final hidden ballot.
type VoteBallot struct {
	Vote       string `json:"vote"`
	Confidence int    `json:"confidence"`
	Reasoning  string `json:"reasoning,omitempty"`
}

// State is the single source of truth for a debate run.
// Steps mutate it directly. The TUI reads it via pointer.
// The mu mutex protects concurrent access in the web handler's goroutine model.
// In Bubble Tea's single-threaded Update() loop, the mutex never contends.
type State struct {
	mu sync.RWMutex

	Phase      Phase
	Topic      string
	SessionDir string

	CurrentTurn      int
	CurrentSpeaker   string // pseudonym
	CurrentSpeakerIx int
	// Legacy compatibility fields retained until old paths are fully removed.
	CurrentRound   int
	CurrentModelIx int

	StatusLine string
	Err        error

	// Chat room data
	Transcript    []TranscriptEvent
	Anchor        AnchorNotes
	ForceVote     bool
	VoteIntents   map[string]bool // pseudonym -> called start_vote
	VotingStarted bool
	VoteBallots   map[string]VoteBallot // pseudonym -> ballot
	FinalOutcome  string
	// Legacy compatibility fields retained for older views/tests.
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string

	// Activity feed
	Activities []Activity
	LogLines   []string

	// Sub-systems
	Cost *CostTracker
	KB   *KnowledgeBase
	Anon *Anonymizer

	// Legacy compatibility fields retained while old codepaths are removed.
	DiscoveryTurns    int
	MaxDiscoveryTurns int
	DiscoveryMessages []DiscoveryMessage

	// Metadata (passed through from RunConfig)
	Metadata map[string]interface{}
}

// NewState creates a new State with initialized maps.
func NewState() *State {
	return &State{
		Phase:        PhaseInit,
		StatusLine:   "Starting...",
		VoteIntents:  make(map[string]bool),
		VoteBallots:  make(map[string]VoteBallot),
		RoundResults: make(map[int]map[string]string),
		RoundSummaries: make(map[int]string),
		Cost:         NewCostTracker(),
		KB:           NewKnowledgeBase(),
		Anon:         NewAnonymizer(),
	}
}

// --- Mutex accessor ---

// Mu returns the state's RWMutex for external callers (e.g. web handler)
// that need to hold a lock while reading or writing multiple fields atomically.
func (s *State) Mu() *sync.RWMutex {
	return &s.mu
}

// --- Logging helpers ---

// Log appends a log line. Safe for concurrent use.
func (s *State) Log(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LogLines = append(s.LogLines, line)
}

// AddActivity appends a structured activity entry. Safe for concurrent use.
func (s *State) AddActivity(entry Activity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Activities = append(s.Activities, entry)
}

// AddSystemActivity appends a system activity entry. Safe for concurrent use.
func (s *State) AddSystemActivity(label string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Activities = append(s.Activities, Activity{IsSystem: true, Label: label})
}

// AddModelActivity appends or updates a model activity entry. Safe for concurrent use.
func (s *State) AddModelActivity(turn int, modelKey, content, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	excerpt := firstLine(content, 60)
	entry := Activity{
		Turn:      turn,
		Round:     turn,
		ModelKey:  modelKey,
		CharCount: len(content),
		Excerpt:   excerpt,
		Status:    status,
	}
	if n := len(s.Activities); n > 0 {
		last := &s.Activities[n-1]
		if last.ModelKey == modelKey && last.Turn == turn && last.Status == "calling" {
			*last = entry
			return
		}
	}
	s.Activities = append(s.Activities, entry)
}

// AddTranscript appends one transcript event and updates deterministic anchor notes.
func (s *State) AddTranscript(event TranscriptEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if event.ID == "" {
		event.ID = fmt.Sprintf("ev_%d", len(s.Transcript)+1)
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	s.Transcript = append(s.Transcript, event)
	s.updateAnchorLocked(event)
}

func (s *State) updateAnchorLocked(event TranscriptEvent) {
	if s.Anchor.Topic == "" {
		s.Anchor.Topic = s.Topic
	}
	s.Anchor.LastUpdatedTurn = event.Turn
	switch event.Role {
	case TranscriptRoleUser:
		content := strings.TrimSpace(event.Content)
		if content != "" {
			s.Anchor.LatestUserInputs = append(s.Anchor.LatestUserInputs, Trunc(content, 200))
			if len(s.Anchor.LatestUserInputs) > 5 {
				s.Anchor.LatestUserInputs = s.Anchor.LatestUserInputs[len(s.Anchor.LatestUserInputs)-5:]
			}
		}
	case TranscriptRoleTool:
		if event.ToolName == "ask_user" {
			s.Anchor.OpenQuestions = append(s.Anchor.OpenQuestions, Trunc(event.Content, 120))
			if len(s.Anchor.OpenQuestions) > 6 {
				s.Anchor.OpenQuestions = s.Anchor.OpenQuestions[len(s.Anchor.OpenQuestions)-6:]
			}
		}
		if event.ToolName == "start_vote" {
			s.Anchor.VoteIntentActors = sortedKeys(s.VoteIntents)
		}
	case TranscriptRoleSystem:
		if strings.Contains(strings.ToLower(event.Content), "decision") {
			s.Anchor.RecentDecisions = append(s.Anchor.RecentDecisions, Trunc(event.Content, 200))
			if len(s.Anchor.RecentDecisions) > 6 {
				s.Anchor.RecentDecisions = s.Anchor.RecentDecisions[len(s.Anchor.RecentDecisions)-6:]
			}
		}
	}
	if s.ForceVote {
		s.Anchor.ForcedVoteByUser = true
	}
}

// AnchorText returns deterministic notes for top-of-context grounding.
func (s *State) AnchorText() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var b strings.Builder
	topic := strings.TrimSpace(s.Anchor.Topic)
	if topic == "" {
		topic = strings.TrimSpace(s.Topic)
	}
	b.WriteString("TOPIC:\n")
	b.WriteString(topic)
	b.WriteString("\n\nDETERMINISTIC RUNNING NOTES:\n")
	if len(s.Anchor.RecentDecisions) > 0 {
		b.WriteString("- Recent decisions:\n")
		for _, d := range s.Anchor.RecentDecisions {
			b.WriteString("  - ")
			b.WriteString(d)
			b.WriteString("\n")
		}
	}
	if len(s.Anchor.OpenQuestions) > 0 {
		b.WriteString("- Open questions:\n")
		for _, q := range s.Anchor.OpenQuestions {
			b.WriteString("  - ")
			b.WriteString(q)
			b.WriteString("\n")
		}
	}
	if len(s.Anchor.LatestUserInputs) > 0 {
		b.WriteString("- Latest operator inputs:\n")
		for _, u := range s.Anchor.LatestUserInputs {
			b.WriteString("  - ")
			b.WriteString(u)
			b.WriteString("\n")
		}
	}
	intents := sortedKeys(s.VoteIntents)
	if len(intents) > 0 {
		b.WriteString("- start_vote signals: ")
		b.WriteString(strings.Join(intents, ", "))
		b.WriteString("\n")
	}
	if s.ForceVote {
		b.WriteString("- Force vote triggered by operator: true\n")
	}
	return strings.TrimSpace(b.String())
}

// SetError transitions to the error phase. Safe for concurrent use.
func (s *State) SetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Phase = PhaseError
	s.Err = err
}

// --- Cost accessors ---

// TotalCost returns the accumulated cost across all rounds.
func (s *State) TotalCost() float64 {
	if s.Cost != nil {
		return s.Cost.TotalCost()
	}
	return 0
}

// --- Helpers ---

func firstLine(s string, maxLen int) string {
	trimmed := trimSpace(s)
	if i := indexByte(trimmed, '\n'); i >= 0 {
		trimmed = trimmed[:i]
	}
	trimmed = trimSpace(trimmed)
	if maxLen <= 0 {
		return ""
	}
	if maxLen <= 3 {
		if len(trimmed) > maxLen {
			return repeatDots(maxLen)
		}
		return trimmed
	}
	if len(trimmed) > maxLen {
		trimmed = trimmed[:maxLen-3] + "..."
	}
	return trimmed
}

func trimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func repeatDots(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '.'
	}
	return string(b)
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// Trunc truncates a string to n characters with ellipsis.
func Trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
