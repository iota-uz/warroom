package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/sim"
)

// DefaultLoader implements debate.SessionLoader using the filesystem (WARROOM_DIR or cwd/sessions).
type DefaultLoader struct {
	FS     sim.FS
	Getenv func(string) string
	Getwd  func() (string, error)
}

// LoadChat loads a transcript-first chat session.
func (l DefaultLoader) LoadChat(sessionID string) (debate.ChatSessionSnapshot, error) {
	if l.FS == nil {
		return debate.ChatSessionSnapshot{}, fmt.Errorf("session loader: FS is nil")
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
			return debate.ChatSessionSnapshot{}, err
		}
		base = filepath.Join(cwd, "sessions")
	}
	sessionDir := filepath.Join(base, sessionID)
	if sessionID == "latest" {
		latest := filepath.Join(base, "latest")
		dest, err := l.FS.Readlink(latest)
		if err != nil {
			return debate.ChatSessionSnapshot{}, err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(base, dest)
		}
		sessionDir = dest
	}
	sd := LoadSessionData(sessionDir, l.FS)
	if sd == nil {
		return debate.ChatSessionSnapshot{}, fmt.Errorf("session not found")
	}
	if sd.Schema != "chat_v2" || sd.Chat == nil {
		return debate.ChatSessionSnapshot{}, fmt.Errorf("legacy sessions are not resumable in chat_v2")
	}
	phase := debate.Phase(sd.Chat.Phase)
	snap := debate.ChatSessionSnapshot{
		SessionDir:       sessionDir,
		Topic:            sd.Topic,
		Phase:            phase,
		CurrentTurn:      sd.Chat.CurrentTurn,
		CurrentSpeaker:   sd.Chat.CurrentSpeaker,
		CurrentSpeakerIx: sd.Chat.CurrentSpeakerIx,
		Transcript:       append([]debate.TranscriptEvent(nil), sd.Chat.Transcript...),
		Anchor:           sd.Chat.Anchor,
		VoteIntents:      copyBoolMap(sd.Chat.VoteIntents),
		VotingStarted:    sd.Chat.VotingStarted,
		VoteBallots:      copyBallotMap(sd.Chat.VoteBallots),
		FinalOutcome:     sd.Chat.FinalOutcome,
		TotalCost:        sd.Chat.TotalCost,
		LogLines:         append([]string(nil), sd.Chat.LogLines...),
	}
	if sd.Anonymization != nil {
		snap.MasterMap = sd.Anonymization.MasterMap
		snap.ReverseMap = sd.Anonymization.ReverseMap
	}
	return snap, nil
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
	return "strategy"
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
