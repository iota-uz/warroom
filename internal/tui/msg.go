package tui

import (
	"encoding/json"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
)

// ActionResultMsg wraps a debate.Result from an async action dispatch.
type ActionResultMsg struct {
	Result debate.Result
}

// initMsg is sent by Init so initial setup runs in Update (mutations are applied).
type initMsg struct{}

// SpinnerTickMsg is sent periodically to animate the spinner.
type SpinnerTickMsg time.Time

// spinnerTickCmd returns a Cmd that sends SpinnerTickMsg after 80ms.
func spinnerTickCmd() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg {
		return SpinnerTickMsg(t)
	})
}

// StreamPreviewMsg carries a streaming event from the model call to the TUI.
type StreamPreviewMsg struct {
	openrouter.StreamEvent
}

// listenForStream returns a Cmd that waits for the next StreamEvent from a channel.
// Returns nil when the channel is closed.
func listenForStream(ch <-chan openrouter.StreamEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return StreamPreviewMsg{ev}
	}
}

// sessionsLoadedMsg carries the result of async session listing.
type sessionsLoadedMsg struct {
	Sessions []session.SessionSummary
}

// parseAskInput parses the raw JSON arguments from an ask_user tool call.
func parseAskInput(argsJSON string) (AskInput, error) {
	var input AskInput
	if err := json.Unmarshal([]byte(argsJSON), &input); err != nil {
		return AskInput{}, fmt.Errorf("parse ask_user args: %w", err)
	}
	return input, nil
}
