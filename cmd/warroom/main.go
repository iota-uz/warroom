package main

import (
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom/internal/cassette"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/sim"
	"github.com/iota-uz/warroom/internal/tui"
	"github.com/iota-uz/warroom/internal/web"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

var (
	topicFile   string
	noDiscovery bool
	resume      string
	cheapMode   bool
	recordPath  string
	replayPath  string
	headless    bool
	snapshotDir string
	presetFlag  string
	webMode     bool
	webPort     int
)

var rootCmd = &cobra.Command{
	Use:   "warroom",
	Short: "War Room — 6-model strategy debate TUI",
	Long:  "Run a multi-LLM strategy debate. Topic is entered in the TUI. Use flags for topic file, no-discovery, or resume.",
	RunE:  run,
}

func init() {
	rootCmd.Flags().StringVar(&topicFile, "topic-file", "", "Load debate brief from file (skip discovery)")
	rootCmd.Flags().BoolVar(&noDiscovery, "no-discovery", false, "Use topic as-is without Opus interview")
	rootCmd.Flags().StringVar(&resume, "resume", "", "Resume session: session ID (e.g. 20260209_123456) or 'latest'")
	rootCmd.Flags().BoolVar(&cheapMode, "cheap", false, "Use cheaper models for local testing")
	rootCmd.Flags().StringVar(&recordPath, "record", "", "Record API responses to cassette JSONL file")
	rootCmd.Flags().StringVar(&replayPath, "replay", "", "Replay debate from cassette JSONL file (no API key needed)")
	rootCmd.Flags().BoolVar(&headless, "headless", false, "Run headless replay (no TUI, prints view snapshots)")
	rootCmd.Flags().StringVar(&snapshotDir, "snapshot-dir", "", "Save headless snapshots as files (with --headless)")
	rootCmd.Flags().StringVar(&presetFlag, "preset", "", "Debate mode: strategy, creative, lifestyle, or polymarket (default: strategy)")
	rootCmd.Flags().BoolVar(&webMode, "web", false, "Start HTTP server with web UI instead of TUI")
	rootCmd.Flags().IntVar(&webPort, "port", 8080, "Port for web server (with --web)")
}

func run(cmd *cobra.Command, args []string) error {
	// Validate flag combinations.
	if recordPath != "" && replayPath != "" {
		return fmt.Errorf("--record and --replay are mutually exclusive")
	}
	if headless && replayPath == "" {
		return fmt.Errorf("--headless requires --replay")
	}
	if snapshotDir != "" && !headless {
		return fmt.Errorf("--snapshot-dir requires --headless")
	}
	if webMode && replayPath != "" {
		return fmt.Errorf("--web and --replay are mutually exclusive")
	}

	// --- Web server mode ---
	if webMode {
		return web.Serve(web.Options{
			Port:        webPort,
			CheapMode:   cheapMode,
			PresetID:    presetFlag,
			NoDiscovery: noDiscovery,
		})
	}

	opts := tui.ModelOpts{
		NoDiscovery:   noDiscovery,
		TopicFile:     topicFile,
		ResumeSession: resume,
		CheapMode:     cheapMode,
		PresetID:      preset.PresetID(presetFlag),
	}

	fs := sim.OSFS{}

	// --- Replay mode ---
	if replayPath != "" {
		absPath, err := filepath.Abs(replayPath)
		if err != nil {
			return fmt.Errorf("resolve replay path: %w", err)
		}
		playbackAPI, err := cassette.LoadPlayback(fs, absPath)
		if err != nil {
			return fmt.Errorf("load cassette: %w", err)
		}
		opts.API = playbackAPI
		opts.SkipAPIKeyCheck = true
		opts.CheapMode = playbackAPI.Header().CheapMode

		// Use cassette's final topic if no topic file given.
		if opts.TopicFile == "" {
			opts.InitialTopic = playbackAPI.FinalTopic()
		}

		// Force no-discovery for headless; for interactive, allow discovery
		// replay if cassette has discovery entries.
		if headless {
			opts.NoDiscovery = true
			return runHeadless(opts, HeadlessConfig{
				SnapshotDir: snapshotDir,
				Width:       120,
				Height:      40,
			})
		}

		// Interactive replay — keep discovery if cassette has it.
		if !playbackAPI.HasDiscovery() {
			opts.NoDiscovery = true
		}

		model := tui.NewModel(opts)
		p := tea.NewProgram(model, tea.WithAltScreen())
		_, err = p.Run()
		return err
	}

	// --- Record mode ---
	if recordPath != "" {
		absPath, err := filepath.Abs(recordPath)
		if err != nil {
			return fmt.Errorf("resolve record path: %w", err)
		}

		// Ensure parent directory exists.
		if err := fs.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
			return fmt.Errorf("create cassette dir: %w", err)
		}

		// Create the recording API wrapping the live API, then pass it to the model.
		clock := sim.WallClock{}
		recorder, err := cassette.NewRecordingAPI(openrouter.NewLiveAPI(), fs, absPath, "", cheapMode, clock)
		if err != nil {
			return fmt.Errorf("init cassette recorder: %w", err)
		}
		opts.API = recorder

		model := tui.NewModel(opts)
		p := tea.NewProgram(model, tea.WithAltScreen())
		finalModel, err := p.Run()
		if err != nil {
			return err
		}

		// Write trailer with the final topic.
		if m, ok := finalModel.(tui.Model); ok {
			_ = recorder.WriteTrailer(m.Runner.State().Topic)
		}
		return nil
	}

	// --- Normal mode ---
	model := tui.NewModel(opts)
	p := tea.NewProgram(model, tea.WithAltScreen())
	_, err := p.Run()
	return err
}
