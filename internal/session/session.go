package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/sim"
)

// DefaultLoader implements debate.SessionLoader using the filesystem (WARROOM_DIR or cwd/sessions).
type DefaultLoader struct {
	FS     sim.FS
	Getenv func(string) string
	Getwd  func() (string, error)
}

func (l DefaultLoader) Load(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) {
	if l.FS == nil {
		return "", "", nil, nil, nil, nil, 0, fmt.Errorf("session loader: FS is nil")
	}
	getenv := l.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	getwd := l.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}

	base := getenv("WARROOM_DIR")
	if base == "" {
		cwd, err := getwd()
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		base = filepath.Join(cwd, "sessions")
	}
	if sessionID == "latest" {
		latest := filepath.Join(base, "latest")
		info, err := l.FS.Lstat(latest)
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return "", "", nil, nil, nil, nil, 0, fmt.Errorf("latest is not a symlink")
		}
		dest, err := l.FS.Readlink(latest)
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(base, dest)
		}
		sessionDir = dest
	} else {
		sessionDir = filepath.Join(base, sessionID)
	}
	if _, err := l.FS.Stat(sessionDir); err != nil {
		return "", "", nil, nil, nil, nil, 0, err
	}
	topic, masterMap, reverseMap, history, summaries, resumeRound, err = LoadState(sessionDir, l.FS)
	return sessionDir, topic, masterMap, reverseMap, history, summaries, resumeRound, err
}

// LoadState reads session state from a session directory.
// It first tries to load from session.json (new format).
// Returns resumeRound = next round to run (0-5), or 6 if complete.
func LoadState(sessionDir string, fs sim.FS) (
	topic string,
	masterMap, reverseMap map[string]string,
	history map[int]map[string]string,
	summaries map[int]string,
	resumeRound int,
	err error,
) {
	// Try new session.json format first.
	if b, e := fs.ReadFile(filepath.Join(sessionDir, "session.json")); e == nil {
		var sd SessionData
		if json.Unmarshal(b, &sd) == nil {
			return loadFromSessionData(&sd)
		}
	}

	// Fallback: legacy format (individual files).
	return loadLegacy(sessionDir, fs)
}

// loadFromSessionData extracts state from a parsed SessionData.
func loadFromSessionData(sd *SessionData) (
	topic string,
	masterMap, reverseMap map[string]string,
	history map[int]map[string]string,
	summaries map[int]string,
	resumeRound int,
	err error,
) {
	topic = sd.Topic
	masterMap = make(map[string]string)
	reverseMap = make(map[string]string)
	history = make(map[int]map[string]string)
	summaries = make(map[int]string)

	if sd.Anonymization != nil {
		masterMap = sd.Anonymization.MasterMap
		reverseMap = sd.Anonymization.ReverseMap
		if masterMap == nil {
			masterMap = make(map[string]string)
		}
		if reverseMap == nil {
			reverseMap = make(map[string]string)
		}
	}

	for key, rd := range sd.Rounds {
		var round int
		if _, e := fmt.Sscanf(key, "%d", &round); e != nil {
			continue
		}
		if len(rd.Results) > 0 {
			history[round] = rd.Results
		}
		if rd.Summary != "" {
			summaries[round] = rd.Summary
		}
	}

	if sd.Status == "complete" {
		resumeRound = 6
		return
	}

	// Find first incomplete round using preset-aware model counts.
	speakingOrder := defaultSpeakingOrder()
	if p := preset.Get(preset.PresetID(sd.Preset)); p != nil {
		speakingOrder = make([][]string, p.RoundCount())
		for i := range speakingOrder {
			speakingOrder[i] = p.SpeakingOrder(i)
		}
	}
	for r := 0; r < len(speakingOrder); r++ {
		if len(history[r]) < len(speakingOrder[r]) {
			resumeRound = r
			return
		}
	}
	resumeRound = len(speakingOrder)
	return
}

// loadLegacy loads from the old per-file format for backward compatibility.
func loadLegacy(sessionDir string, fs sim.FS) (
	topic string,
	masterMap, reverseMap map[string]string,
	history map[int]map[string]string,
	summaries map[int]string,
	resumeRound int,
	err error,
) {
	masterMap = make(map[string]string)
	reverseMap = make(map[string]string)
	history = make(map[int]map[string]string)
	summaries = make(map[int]string)

	if b, e := fs.ReadFile(filepath.Join(sessionDir, "topic.txt")); e == nil {
		topic = strings.TrimSpace(string(b))
	}
	if b, e := fs.ReadFile(filepath.Join(sessionDir, "anonymization_map.json")); e == nil {
		var data struct {
			MasterMap  map[string]string `json:"master_map"`
			ReverseMap map[string]string `json:"reverse_map"`
		}
		if json.Unmarshal(b, &data) == nil {
			masterMap = data.MasterMap
			reverseMap = data.ReverseMap
			if len(reverseMap) == 0 && len(masterMap) > 0 {
				for k, v := range masterMap {
					reverseMap[v] = k
				}
			}
		}
	}

	for r := 0; r <= 5; r++ {
		roundPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d.json", r))
		if b, e := fs.ReadFile(roundPath); e == nil {
			var data struct {
				Results map[string]string `json:"results"`
			}
			if json.Unmarshal(b, &data) == nil && len(data.Results) > 0 {
				history[r] = data.Results
			}
		}
		if history[r] == nil {
			history[r] = make(map[string]string)
			for _, name := range defaultSpeakingOrder()[r] {
				p := filepath.Join(sessionDir, fmt.Sprintf("round_%d_%s.txt", r, name))
				if b, e := fs.ReadFile(p); e == nil {
					history[r][name] = string(b)
				}
			}
		}
		if len(history[r]) < len(defaultSpeakingOrder()[r]) {
			resumeRound = r
			return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
		}
		sumPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d_summary.md", r))
		if b, e := fs.ReadFile(sumPath); e == nil {
			lines := strings.SplitN(string(b), "\n", 3)
			if len(lines) >= 3 {
				summaries[r] = strings.TrimSpace(lines[2])
			}
		}
	}
	resumeRound = 6
	return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
}

// LoadSessionData reads and parses session.json from a directory.
// Returns nil if file doesn't exist or is invalid.
func LoadSessionData(sessionDir string, fs sim.FS) *SessionData {
	b, err := fs.ReadFile(filepath.Join(sessionDir, "session.json"))
	if err != nil {
		return nil
	}
	var sd SessionData
	if json.Unmarshal(b, &sd) != nil {
		return nil
	}
	return &sd
}

// ReadPreset reads the preset from session data. Returns "strategy" as default.
func ReadPreset(sessionDir string, fs sim.FS) string {
	if sd := LoadSessionData(sessionDir, fs); sd != nil && sd.Preset != "" {
		return sd.Preset
	}
	// Legacy fallback: try preset.txt.
	b, err := fs.ReadFile(filepath.Join(sessionDir, "preset.txt"))
	if err != nil {
		return "strategy"
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return "strategy"
	}
	return id
}

// VoteTally computes weighted YES/NO from r5 responses.
// Supports both YES/NO (strategy preset) and BET/PASS (polymarket preset).
// Tries JSON first (from CallWithResponseFormat/VoteSchema), then falls back to regex/plain text.
// Returns non-nil details slice so callers can safely range or len(details).
func VoteTally(r5 map[string]string) (weightedYes, weightedNo float64, details []string) {
	details = []string{}
	confRe := regexp.MustCompile(`(?i)CONFIDENCE[:\s]*(\d+)(?:\s*/\s*100)?`)
	for name, resp := range r5 {
		var vote struct {
			Vote       string `json:"vote"`
			Confidence int    `json:"confidence"`
		}
		if err := json.Unmarshal([]byte(resp), &vote); err == nil && vote.Vote != "" {
			if vote.Confidence <= 0 {
				vote.Confidence = 50
			}
			vote.Confidence = min(100, max(0, vote.Confidence))
			w := float64(vote.Confidence)
			switch strings.ToUpper(vote.Vote) {
			case "YES", "BET":
				label := strings.ToUpper(vote.Vote)
				weightedYes += w
				details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, vote.Confidence, vote.Confidence))
			case "NO", "PASS":
				label := strings.ToUpper(vote.Vote)
				weightedNo += w
				details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, vote.Confidence, vote.Confidence))
			default:
				details = append(details, fmt.Sprintf("- **%s**: UNCLEAR (confidence: %d/100)", strings.ToUpper(name), vote.Confidence))
			}
			continue
		}
		// Fallback: regex-based parsing for plain-text responses
		u := strings.ToUpper(resp)
		conf := 50
		if m := confRe.FindStringSubmatch(resp); len(m) > 1 {
			fmt.Sscanf(m[1], "%d", &conf) //nolint:errcheck
		}
		conf = min(100, max(0, conf))
		// Strip markdown bold markers for cleaner matching
		clean := strings.ReplaceAll(u, "**", "")
		// Match "VOTE: X", "VOTE:X", or standalone bold "X" (from stripped **X**)
		yes := strings.Contains(clean, "VOTE: YES") || strings.Contains(clean, "VOTE:YES") || strings.Contains(u, "**YES**")
		bet := strings.Contains(clean, "VOTE: BET") || strings.Contains(clean, "VOTE:BET") || strings.Contains(u, "**BET**")
		no := strings.Contains(clean, "VOTE: NO") || strings.Contains(clean, "VOTE:NO") || strings.Contains(u, "**NO**")
		pass := strings.Contains(clean, "VOTE: PASS") || strings.Contains(clean, "VOTE:PASS") || strings.Contains(u, "**PASS**")
		// Also match "Verdict: DEPLOY" and "Verdict: PASS" patterns from polymarket
		deploy := strings.Contains(clean, "VERDICT: DEPLOY") || strings.Contains(u, "**DEPLOY**")
		verdictPass := strings.Contains(clean, "VERDICT: PASS") || strings.Contains(clean, "VERDICT: REDUCE")
		if yes || bet || deploy {
			label := "YES"
			if bet {
				label = "BET"
			} else if deploy {
				label = "DEPLOY"
			}
			weightedYes += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, conf, conf))
		} else if no || pass || verdictPass {
			label := "NO"
			if pass || verdictPass {
				label = "PASS"
			}
			weightedNo += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, conf, conf))
		} else {
			details = append(details, fmt.Sprintf("- **%s**: UNCLEAR (confidence: %d/100)", strings.ToUpper(name), conf))
		}
	}
	return weightedYes, weightedNo, details
}

// defaultSpeakingOrder returns the Strategy preset's speaking order as a fallback.
func defaultSpeakingOrder() [][]string {
	return [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
		{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
	}
}
