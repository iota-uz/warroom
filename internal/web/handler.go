package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
)

// handleHealth returns server health status.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": version,
	})
}

// handleConfig returns available models, presets, and API key status.
func handleConfig(w http.ResponseWriter, _ *http.Request) {
	models := make([]map[string]string, 0, len(config.Models))
	keys := make([]string, 0, len(config.Models))
	for k := range config.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		models = append(models, map[string]string{
			"key":     k,
			"modelID": config.Models[k],
		})
	}

	presets := make([]map[string]string, 0)
	for _, p := range preset.All() {
		presets = append(presets, map[string]string{
			"id":          string(p.ID),
			"name":        p.Name,
			"description": p.Description,
		})
	}

	hasKey := config.APIKey(os.Getenv) != ""
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"models":    models,
		"presets":   presets,
		"hasAPIKey": hasKey,
	})
}

// handleSessions lists available session directories.
func handleSessions(w http.ResponseWriter, _ *http.Request) {
	basePath := sessionsBasePath()
	entries, err := os.ReadDir(basePath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"sessions": []interface{}{},
		})
		return
	}

	type sessionInfo struct {
		ID        string `json:"id"`
		Topic     string `json:"topic"`
		Status    string `json:"status"`
		CreatedAt string `json:"created_at,omitempty"`
	}
	sessions := make([]sessionInfo, 0)
	fs := sim.OSFS{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "latest" {
			continue
		}
		dir := filepath.Join(basePath, e.Name())

		// Try new session.json format first.
		if sd := session.LoadSessionData(dir, fs); sd != nil {
			sessions = append(sessions, sessionInfo{
				ID:        sd.ID,
				Topic:     sd.Topic,
				Status:    sd.Status,
				CreatedAt: sd.CreatedAt.Format("2006-01-02T15:04:05Z"),
			})
			continue
		}

		// Legacy fallback.
		topic, _, _, _, _, resumeRound, loadErr := session.LoadState(dir, fs)
		status := "in_progress"
		if loadErr != nil {
			status = "error"
		} else if resumeRound >= 6 {
			status = "complete"
		}
		sessions = append(sessions, sessionInfo{
			ID:     e.Name(),
			Topic:  topic,
			Status: status,
		})
	}
	// Sort by created_at desc, falling back to ID desc.
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].CreatedAt != "" && sessions[j].CreatedAt != "" {
			return sessions[i].CreatedAt > sessions[j].CreatedAt
		}
		return sessions[i].ID > sessions[j].ID
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"sessions": sessions,
	})
}

// handleSession returns details for a specific session.
func handleSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") || id == "." {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid session id"})
		return
	}
	basePath := sessionsBasePath()
	dir := filepath.Join(basePath, id)
	fs := sim.OSFS{}

	// Try new session.json format first.
	if sd := session.LoadSessionData(dir, fs); sd != nil {
		writeJSON(w, http.StatusOK, sd)
		return
	}

	// Legacy fallback.
	topic, _, _, history, summaries, resumeRound, err := session.LoadState(dir, fs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	status := "in_progress"
	if resumeRound >= 6 {
		status = "complete"
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":        id,
		"topic":     topic,
		"status":    status,
		"rounds":    history,
		"summaries": summaries,
	})
}

// sessionsBasePath resolves the sessions directory.
func sessionsBasePath() string {
	if dir := os.Getenv("WARROOM_DIR"); dir != "" {
		return dir
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "sessions"
	}
	return filepath.Join(cwd, "sessions")
}

// writeJSON writes a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
