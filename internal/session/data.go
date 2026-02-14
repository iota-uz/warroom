package session

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/iota-uz/warroom/debate"
)

// SessionData is the single-file JSON representation of a debate session.
type SessionData struct {
	Schema    string    `json:"schema,omitempty"` // "chat_v2"
	ID        string    `json:"id"`
	Topic     string    `json:"topic"`
	Preset    string    `json:"preset,omitempty"`
	Status    string    `json:"status"` // "in_progress", "complete", "error"
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Anonymization *AnonymizationData       `json:"anonymization,omitempty"`
	Discovery     []DiscoveryMessage        `json:"discovery,omitempty"`
	Rounds        map[string]*RoundData     `json:"rounds,omitempty"`
	Verdict       string                    `json:"verdict,omitempty"`
	CostReport    string                    `json:"cost_report,omitempty"`
	KnowledgeBase map[string]any            `json:"knowledge_base,omitempty"`
	Chat          *ChatData                 `json:"chat,omitempty"`
}

// DiscoveryMessage is a single message in the discovery conversation.
type DiscoveryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AnonymizationData holds the codename mappings.
type AnonymizationData struct {
	MasterMap  map[string]string `json:"master_map"`
	ReverseMap map[string]string `json:"reverse_map"`
}

// RoundData holds all data for a single debate round.
type RoundData struct {
	Name      string            `json:"name"`
	Results   map[string]string `json:"results,omitempty"`
	Reasoning map[string]string `json:"reasoning,omitempty"`
	Summary   string            `json:"summary,omitempty"`
}

// ChatData is the transcript-first session payload for single-room mode.
type ChatData struct {
	Phase            string                        `json:"phase"`
	CurrentTurn      int                           `json:"current_turn"`
	CurrentSpeaker   string                        `json:"current_speaker,omitempty"`
	CurrentSpeakerIx int                           `json:"current_speaker_ix"`
	Transcript       []debate.TranscriptEvent      `json:"transcript,omitempty"`
	Anchor           debate.AnchorNotes            `json:"anchor"`
	VoteIntents      map[string]bool               `json:"vote_intents,omitempty"`
	VotingStarted    bool                          `json:"voting_started,omitempty"`
	VoteBallots      map[string]debate.VoteBallot  `json:"vote_ballots,omitempty"`
	FinalOutcome     string                        `json:"final_outcome,omitempty"`
	TotalCost        float64                       `json:"total_cost"`
	LogLines         []string                      `json:"log_lines,omitempty"`
}

var nonAlphaNum = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify converts a topic string into a URL-friendly slug.
// Lowercased, non-alphanumeric chars replaced with hyphens, collapsed, max 60 chars.
func Slugify(topic string) string {
	s := strings.ToLower(topic)
	s = nonAlphaNum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 60 {
		s = s[:60]
		// Don't end on a partial word/hyphen.
		if i := strings.LastIndex(s, "-"); i > 30 {
			s = s[:i]
		}
	}
	s = strings.TrimRight(s, "-")
	if s == "" {
		s = "session"
	}
	return s
}

const base36Chars = "0123456789abcdefghijklmnopqrstuvwxyz"

// GenerateID creates a session ID: {random8}-{slug}.
func GenerateID(topic string) string {
	slug := Slugify(topic)
	random := make([]byte, 8)
	for i := range random {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(base36Chars))))
		if err != nil {
			// Fallback: use zero (extremely unlikely to fail).
			n = big.NewInt(0)
		}
		random[i] = base36Chars[n.Int64()]
	}
	return fmt.Sprintf("%s-%s", string(random), slug)
}
