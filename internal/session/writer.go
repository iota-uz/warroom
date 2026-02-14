package session

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/sim"
)

// Writer implements debate.SessionWriter using a single session.json file.
// It holds the full SessionData in memory and flushes on every write.
// All methods are safe for concurrent use.
type Writer struct {
	mu       sync.Mutex
	root     string // sessions/<id>
	fs       sim.FS
	clock    sim.Clock
	basePath string
	data     *SessionData
}

// NewWriter creates a SessionWriter that writes a single session.json.
func NewWriter(fs sim.FS, clock sim.Clock, basePath string) *Writer {
	return &Writer{
		fs:       fs,
		clock:    clock,
		basePath: basePath,
	}
}

// EnsureDir creates the session directory using a slug-based ID derived from topic.
// On first call it generates the ID and creates the directory.
// Subsequent calls return the existing directory.
func (w *Writer) EnsureDir(topic string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.root != "" {
		return w.root, nil
	}
	id := GenerateID(topic)
	w.root = filepath.Join(w.basePath, id)
	if err := w.fs.MkdirAll(w.root, 0755); err != nil {
		w.root = ""
		return "", err
	}
	now := w.clock.Now().UTC()
	w.data = &SessionData{
		Schema:    "chat_v2",
		ID:        id,
		Topic:     topic,
		Status:    "in_progress",
		CreatedAt: now,
		UpdatedAt: now,
		Rounds:    make(map[string]*RoundData),
	}
	return w.root, w.flushLocked()
}

// Dir returns the session directory path (empty if not yet created).
func (w *Writer) Dir() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.root
}

// SetDir sets the session directory directly (used for resume).
// It loads the existing session.json if present.
func (w *Writer) SetDir(dir string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.root = dir
	// Try to load existing session.json.
	if b, err := w.fs.ReadFile(filepath.Join(dir, "session.json")); err == nil {
		var sd SessionData
		if json.Unmarshal(b, &sd) == nil {
			w.data = &sd
			return
		}
	}
	// Fallback: create empty data for legacy or missing sessions.
	w.data = &SessionData{
		ID:        filepath.Base(dir),
		Status:    "in_progress",
		CreatedAt: w.clock.Now().UTC(),
		UpdatedAt: w.clock.Now().UTC(),
		Rounds:    make(map[string]*RoundData),
	}
}

func (w *Writer) ensureDataLocked() {
	if w.data == nil {
		w.data = &SessionData{
			Schema:    "chat_v2",
			Status:    "in_progress",
			CreatedAt: w.clock.Now().UTC(),
			UpdatedAt: w.clock.Now().UTC(),
			Rounds:    make(map[string]*RoundData),
		}
	}
	if w.data.Rounds == nil {
		w.data.Rounds = make(map[string]*RoundData)
	}
}

func (w *Writer) flushLocked() error {
	if w.root == "" || w.data == nil {
		return nil
	}
	w.data.UpdatedAt = w.clock.Now().UTC()
	b, err := json.MarshalIndent(w.data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session.json: %w", err)
	}
	return w.fs.WriteFile(filepath.Join(w.root, "session.json"), b, 0644)
}

func (w *Writer) ensureRoundLocked(round int) *RoundData {
	key := strconv.Itoa(round)
	if w.data.Rounds[key] == nil {
		w.data.Rounds[key] = &RoundData{
			Results:   make(map[string]string),
			Reasoning: make(map[string]string),
		}
	}
	return w.data.Rounds[key]
}

func (w *Writer) WriteTopic(topic string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	w.data.Topic = topic
	return w.flushLocked()
}

// WritePreset persists the preset ID into session data.
func (w *Writer) WritePreset(presetID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	if presetID == "" {
		presetID = "strategy"
	}
	w.data.Preset = presetID
	return w.flushLocked()
}

func (w *Writer) WriteRound(round int, name string, _ string, results map[string]string, _ [][]string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	rd := w.ensureRoundLocked(round)
	rd.Name = name
	for k, v := range results {
		rd.Results[k] = v
	}
	return w.flushLocked()
}

func (w *Writer) WriteRoundModel(round int, model string, text string, reasoning string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	rd := w.ensureRoundLocked(round)
	rd.Results[model] = text
	if reasoning != "" {
		rd.Reasoning[model] = reasoning
	}
	return w.flushLocked()
}

func (w *Writer) WriteRoundSummary(round int, summary string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	rd := w.ensureRoundLocked(round)
	rd.Summary = summary
	return w.flushLocked()
}

func (w *Writer) WriteAnonymization(masterMap, reverseMap map[string]string, _ string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	w.data.Anonymization = &AnonymizationData{
		MasterMap:  masterMap,
		ReverseMap: reverseMap,
	}
	return w.flushLocked()
}

func (w *Writer) WriteVerdict(_ string, _ string, _, _ map[string]string, _ float64, voteDetails []string, verdictTitle, _, _ string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	w.data.Verdict = verdictTitle
	if len(voteDetails) > 0 {
		w.data.Verdict += "\n" + strings.Join(voteDetails, "\n")
	}
	w.data.Status = "complete"
	return w.flushLocked()
}

func (w *Writer) WriteCostReport(report string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	w.data.CostReport = report
	return w.flushLocked()
}

func (w *Writer) WriteKnowledgeBase(data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	var kb map[string]any
	if err := json.Unmarshal(data, &kb); err != nil {
		return fmt.Errorf("unmarshal knowledge base: %w", err)
	}
	w.data.KnowledgeBase = kb
	return w.flushLocked()
}

func (w *Writer) WriteChatState(snapshot debate.ChatSessionSnapshot) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureDataLocked()
	w.data.Schema = "chat_v2"
	if snapshot.Topic != "" {
		w.data.Topic = snapshot.Topic
	}
	if w.data.Anonymization == nil {
		w.data.Anonymization = &AnonymizationData{}
	}
	w.data.Anonymization.MasterMap = snapshot.MasterMap
	w.data.Anonymization.ReverseMap = snapshot.ReverseMap
	w.data.Chat = &ChatData{
		Phase:            snapshot.Phase.String(),
		CurrentTurn:      snapshot.CurrentTurn,
		CurrentSpeaker:   snapshot.CurrentSpeaker,
		CurrentSpeakerIx: snapshot.CurrentSpeakerIx,
		Transcript:       append([]debate.TranscriptEvent(nil), snapshot.Transcript...),
		Anchor:           snapshot.Anchor,
		VoteIntents:      copyBoolMap(snapshot.VoteIntents),
		VotingStarted:    snapshot.VotingStarted,
		VoteBallots:      copyBallotMap(snapshot.VoteBallots),
		FinalOutcome:     snapshot.FinalOutcome,
		TotalCost:        snapshot.TotalCost,
		LogLines:         append([]string(nil), snapshot.LogLines...),
	}
	if snapshot.Phase == debate.PhaseComplete {
		w.data.Status = "complete"
	} else if snapshot.Phase == debate.PhaseError {
		w.data.Status = "error"
	} else {
		w.data.Status = "in_progress"
	}
	return w.flushLocked()
}

// Data returns a snapshot of the current session data.
// The returned copy is safe to read without holding the writer's lock.
func (w *Writer) Data() SessionData {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.data == nil {
		return SessionData{}
	}
	return *w.data
}

func copyBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyBallotMap(in map[string]debate.VoteBallot) map[string]debate.VoteBallot {
	out := make(map[string]debate.VoteBallot, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
