package session

import (
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/iota-uz/warroom/internal/sim"
)

// SessionSummary is a lightweight summary of a session for listing/display.
type SessionSummary struct {
	ID        string
	Topic     string
	Status    string // "in_progress", "complete", "error"
	CreatedAt time.Time
}

// ListRecent returns the most recent chat_v2 sessions from basePath, sorted by CreatedAt desc.
// Returns an empty slice on any error (non-existent dir, etc.).
func ListRecent(basePath string, limit int) []SessionSummary {
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return nil
	}

	var sessions []SessionSummary
	fs := sim.OSFS{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "latest" {
			continue
		}
		dir := filepath.Join(basePath, e.Name())
		sd := LoadSessionData(dir, fs)
		if sd == nil || sd.Schema != "chat_v2" || sd.Chat == nil {
			continue
		}
		sessions = append(sessions, SessionSummary{
			ID:        sd.ID,
			Topic:     sd.Topic,
			Status:    sd.Status,
			CreatedAt: sd.CreatedAt,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreatedAt.After(sessions[j].CreatedAt)
	})

	if limit > 0 && len(sessions) > limit {
		sessions = sessions[:limit]
	}
	return sessions
}
