package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom2/internal/config"
	"github.com/iota-uz/warroom2/internal/debate"
	"github.com/iota-uz/warroom2/internal/openrouter"
	"github.com/iota-uz/warroom2/internal/session"
)

// Tea message types for driving the debate flow asynchronously.

// APICallResult is sent when an OpenRouter API call completes.
type APICallResult struct {
	ModelKey string
	Content  string
	Prompt   int
	Complete int
	Err      error
}

// DiscoveryResult is sent when discovery (Opus interview) returns a topic.
type DiscoveryResult struct {
	Topic string
	Err   error
}

// SmokeTestResult is sent after smoke test completes.
type SmokeTestResult struct {
	OK  bool
	Err error
}

// RoundSummaryResult is sent when round summary generation completes.
type RoundSummaryResult struct {
	Round   int
	Summary string
	Err     error
}

// AutoModResult is sent when auto-moderator analysis completes.
type AutoModResult struct {
	Round int
	Note  string
	Err   error
}

// UserInput is sent when the user submits a line (discovery or moderator pause).
type UserInput struct {
	Line string
}

// TopicLoadedMsg is sent when topic file has been read.
type TopicLoadedMsg struct {
	Topic string
	Err   error
}

// SessionLoadedMsg is sent when a session to resume has been loaded.
type SessionLoadedMsg struct {
	SessionDir  string
	Topic       string
	MasterMap   map[string]string
	ReverseMap  map[string]string
	History     map[int]map[string]string
	Summaries   map[int]string
	ResumeRound int
	Err         error
}

// RoundSummaryDone is sent when round summary generation completes.
type RoundSummaryDone struct {
	Round   int
	Summary string
	Err     error
}

// AutoModDone is sent when auto-moderator note is ready.
type AutoModDone struct {
	Round int
	Note  string
	Err   error
}

// DiscoveryStepResult is sent when a single discovery step completes.
type DiscoveryStepResult struct {
	Content   string                  // text response (may contain SETUP_BLOCK)
	ToolCalls []openrouter.ToolCallInfo // non-empty if Opus called ask_user
	Prompt    int
	Complete  int
	Err       error
}

// DiscoveryStepCmd makes one discovery API call and returns DiscoveryStepResult.
func DiscoveryStepCmd(messages []openrouter.DiscoveryMessage, tools []openrouter.ToolDefinition, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		content, toolCalls, pt, ct, err := openrouter.CallDiscoveryStep(messages, tools, maxTokens)
		return DiscoveryStepResult{
			Content:   content,
			ToolCalls: toolCalls,
			Prompt:    pt,
			Complete:  ct,
			Err:       err,
		}
	}
}

// parseAskInput parses the raw JSON arguments from an ask_user tool call.
func parseAskInput(argsJSON string) (AskInput, error) {
	var input AskInput
	if err := json.Unmarshal([]byte(argsJSON), &input); err != nil {
		return AskInput{}, fmt.Errorf("parse ask_user args: %w", err)
	}
	return input, nil
}

// APICallCmd returns a Cmd that calls OpenRouter and sends APICallResult.
func APICallCmd(modelKey string, messages []openrouter.Message, maxTokens int) tea.Cmd {
	return func() tea.Msg {
		content, pt, ct, err := openrouter.Call(modelKey, messages, maxTokens)
		return APICallResult{
			ModelKey: modelKey,
			Content:  content,
			Prompt:   pt,
			Complete: ct,
			Err:      err,
		}
	}
}

// CallWithToolsCmd runs OpenRouter with tools (agentic loop) and sends APICallResult.
// exec.DebateHistory and exec.RoundForRecord are set inside the Cmd from roundResults and roundN.
func CallWithToolsCmd(
	modelKey string,
	messages []openrouter.Message,
	maxTokens int,
	roundN int,
	exec *debate.Executor,
	costDetail *debate.CostTracker,
	roundResults map[int]map[string]string,
) tea.Cmd {
	return func() tea.Msg {
		exec.DebateHistory = roundResults
		exec.RoundForRecord = roundN
		var recordUsage func(int, string, int, int)
		if costDetail != nil {
			recordUsage = func(rn int, mk string, pt, ct int) { costDetail.Record(rn, mk, pt, ct) }
		}
		content, _, err := openrouter.CallWithTools(modelKey, messages, maxTokens, roundN, exec, true, nil, recordUsage)
		if err != nil {
			return APICallResult{ModelKey: modelKey, Err: err}
		}
		return APICallResult{ModelKey: modelKey, Content: content, Err: nil}
	}
}

// loadTopicFileCmd reads a topic from a file and sends TopicLoadedMsg.
func loadTopicFileCmd(path string) tea.Cmd {
	return func() tea.Msg {
		b, err := os.ReadFile(path)
		if err != nil {
			return TopicLoadedMsg{Err: err}
		}
		return TopicLoadedMsg{Topic: strings.TrimSpace(string(b))}
	}
}

// RoundSummaryCmd runs the summarizer and sends RoundSummaryDone.
func RoundSummaryCmd(round int, results map[string]string, topic string) tea.Cmd {
	return func() tea.Msg {
		// Build input in stable speaker order
		var parts []string
		if round >= 0 && round < len(config.SpeakingOrderByRound) {
			order := config.SpeakingOrderByRound[round]
			for _, k := range order {
				if v, ok2 := results[k]; ok2 {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
			for k, v := range results {
				if !sliceContains(order, k) {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
		} else {
			for k, v := range results {
				parts = append(parts, "---\n### "+k+"\n"+v)
			}
		}
		input := strings.Join(parts, "\n")
		if len(input) > 30000 {
			input = input[:30000] + "\n... [truncated]"
		}
		msgs := []openrouter.Message{
			{Role: "system", Content: "You are the War Room Moderator. Summarize the round into argument-threaded format. Group by TOPIC/ARGUMENT. End with: Strongest proposals, Dead proposals, Key questions, Consensus. Dense. Max 1500 words."},
			{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
		}
		summary, _, _, err := openrouter.Call("summarizer", msgs, 5000)
		if err != nil {
			return RoundSummaryDone{Round: round, Err: err}
		}
		return RoundSummaryDone{Round: round, Summary: summary}
	}
}

// AutoModCmd runs the auto-moderator and sends AutoModDone.
func AutoModCmd(round int, results map[string]string) tea.Cmd {
	return func() tea.Msg {
		var parts []string
		if round >= 0 && round < len(config.SpeakingOrderByRound) {
			order := config.SpeakingOrderByRound[round]
			for _, k := range order {
				if v, ok2 := results[k]; ok2 {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
			for k, v := range results {
				if !sliceContains(order, k) {
					parts = append(parts, "---\n### "+k+"\n"+v)
				}
			}
		} else {
			for k, v := range results {
				parts = append(parts, "---\n### "+k+"\n"+v)
			}
		}
		input := strings.Join(parts, "\n")
		if len(input) > 25000 {
			input = input[:25000] + "\n... [truncated]"
		}
		msgs := []openrouter.Message{
			{Role: "system", Content: "You are the War Room auto-moderator. Produce a SHORT (2-4 sentence) nudge for the next round. Refer to proposals by codename only. Output: [AUTO-MODERATOR]: <nudge>. If no nudge needed: [AUTO-MODERATOR]: Round was productive. Continue."},
			{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
		}
		note, _, _, err := openrouter.Call("moderator", msgs, 500)
		if err != nil {
			return AutoModDone{Round: round, Err: err}
		}
		return AutoModDone{Round: round, Note: strings.TrimSpace(note)}
	}
}

// LoadResumeCmd loads session state from disk and sends SessionLoadedMsg.
func LoadResumeCmd(sessionID string) tea.Cmd {
	return func() tea.Msg {
		base := os.Getenv("WARROOM_DIR")
		if base == "" {
			cwd, _ := os.Getwd()
			base = filepath.Join(cwd, "sessions")
		}
		var sessionDir string
		if sessionID == "latest" {
			latest := filepath.Join(base, "latest")
			info, err := os.Lstat(latest)
			if err != nil {
				return SessionLoadedMsg{Err: err}
			}
			if info.Mode()&os.ModeSymlink == 0 {
				return SessionLoadedMsg{Err: fmt.Errorf("latest is not a symlink")}
			}
			dest, err := os.Readlink(latest)
			if err != nil {
				return SessionLoadedMsg{Err: err}
			}
			if !filepath.IsAbs(dest) {
				dest = filepath.Join(base, dest)
			}
			sessionDir = dest
		} else {
			sessionDir = filepath.Join(base, sessionID)
		}
		if _, err := os.Stat(sessionDir); err != nil {
			return SessionLoadedMsg{Err: err}
		}
		topic, master, reverse, hist, sums, resumeRound, err := session.LoadState(sessionDir)
		if err != nil {
			return SessionLoadedMsg{Err: err}
		}
		return SessionLoadedMsg{
			SessionDir:  sessionDir,
			Topic:       topic,
			MasterMap:   master,
			ReverseMap:  reverse,
			History:     hist,
			Summaries:   sums,
			ResumeRound: resumeRound,
		}
	}
}

func sliceContains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}
