package debate

import "sync"

// Phase represents the current stage of a debate.
type Phase string

const (
	PhaseInit         Phase = "init"
	PhaseAPIKeySetup  Phase = "api_key_setup"
	PhaseTopicInput   Phase = "topic_input"
	PhaseResumeLoad   Phase = "resume_loading"
	PhaseLoadingTopic Phase = "loading_topic"
	PhaseDiscovery    Phase = "discovery"
	PhaseAskUser      Phase = "ask_user"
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
	Round     int
	ModelKey  string
	CharCount int
	Excerpt   string // first ~60 chars of response, or tool progress
	Status    string // "done", "calling", "error"
	IsSystem  bool
	Label     string // for system entries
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

	CurrentRound   int
	CurrentModelIx int

	StatusLine string
	Err        error

	// Round data
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string

	// Activity feed
	Activities []Activity
	LogLines   []string

	// Sub-systems
	Cost *CostTracker
	KB   *KnowledgeBase
	Anon *Anonymizer

	// Discovery state
	DiscoveryTurns    int
	MaxDiscoveryTurns int
	DiscoveryMessages []DiscoveryMessage

	// Metadata (passed through from RunConfig)
	Metadata map[string]interface{}
}

// NewState creates a new State with initialized maps.
func NewState() *State {
	return &State{
		Phase:             PhaseInit,
		RoundResults:      make(map[int]map[string]string),
		RoundSummaries:    make(map[int]string),
		StatusLine:        "Starting...",
		Cost:              NewCostTracker(),
		KB:                NewKnowledgeBase(),
		Anon:              NewAnonymizer(),
		MaxDiscoveryTurns: 5,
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
func (s *State) AddModelActivity(round int, modelKey, content, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	excerpt := firstLine(content, 60)
	entry := Activity{
		Round:     round,
		ModelKey:  modelKey,
		CharCount: len(content),
		Excerpt:   excerpt,
		Status:    status,
	}
	if n := len(s.Activities); n > 0 {
		last := &s.Activities[n-1]
		if last.ModelKey == modelKey && last.Round == round && last.Status == "calling" {
			*last = entry
			return
		}
	}
	s.Activities = append(s.Activities, entry)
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

// Trunc truncates a string to n characters with ellipsis.
func Trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
