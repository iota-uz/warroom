package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom2/internal/sim"
	"github.com/iota-uz/warroom2/internal/tui"
)

// HeadlessConfig controls headless replay behavior.
type HeadlessConfig struct {
	SnapshotDir string // if non-empty, save snapshots as files; otherwise print to stdout
	Width       int    // simulated terminal width
	Height      int    // simulated terminal height
}

const headlessMaxSteps = 500

// runHeadless drives the TUI model loop without a terminal, outputting view
// snapshots at each phase transition. Uses sim.ExecuteCmd to execute tea.Cmds
// synchronously (same pattern as sim.RunSimulation).
func runHeadless(opts tui.ModelOpts, cfg HeadlessConfig) error {
	model := tui.NewModel(opts)

	// Execute Init.
	initCmd := model.Init()
	msgs := sim.ExecuteCmd(initCmd)

	// Inject WindowSizeMsg for View rendering.
	wsm := tea.WindowSizeMsg{Width: cfg.Width, Height: cfg.Height}
	msgs = append([]tea.Msg{wsm}, msgs...)

	prevPhase := ""
	snapshotIdx := 0

	if cfg.SnapshotDir != "" {
		if err := os.MkdirAll(cfg.SnapshotDir, 0755); err != nil {
			return fmt.Errorf("create snapshot dir: %w", err)
		}
	}

	for step := 0; step < headlessMaxSteps; step++ {
		if len(msgs) == 0 {
			state := model.GetState()
			if state.Phase == "complete" || state.Phase == "error" {
				break
			}
			return fmt.Errorf("headless: stuck at phase %q after %d steps (no messages)", state.Phase, step)
		}

		msg := msgs[0]
		msgs = msgs[1:]

		updated, cmd := model.Update(msg)
		m, ok := updated.(tui.Model)
		if !ok {
			return fmt.Errorf("headless: Update returned unexpected type %T", updated)
		}
		model = m

		// Capture snapshot on phase transitions.
		state := model.GetState()
		if state.Phase != prevPhase {
			viewOutput := model.View()
			stripped := sim.StripANSI(viewOutput)
			if err := outputSnapshot(cfg, snapshotIdx, state.Phase, stripped); err != nil {
				return err
			}
			snapshotIdx++
			prevPhase = state.Phase
		}

		if state.Phase == "complete" || state.Phase == "error" {
			if state.Phase == "error" && state.Err != nil {
				return fmt.Errorf("headless: debate ended with error: %w", state.Err)
			}
			break
		}

		newMsgs := sim.ExecuteCmd(cmd)
		msgs = append(msgs, newMsgs...)
	}

	return nil
}

func outputSnapshot(cfg HeadlessConfig, idx int, phase, content string) error {
	if cfg.SnapshotDir != "" {
		filename := fmt.Sprintf("%02d_%s.txt", idx, sanitizePhase(phase))
		path := filepath.Join(cfg.SnapshotDir, filename)
		return os.WriteFile(path, []byte(content), 0644)
	}

	// Print to stdout.
	fmt.Printf("\n=== PHASE: %s ===\n", phase)
	fmt.Println(content)
	fmt.Println(strings.Repeat("─", 80))
	return nil
}

func sanitizePhase(phase string) string {
	return strings.ReplaceAll(phase, " ", "_")
}
