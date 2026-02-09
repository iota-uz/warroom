package main

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom2/internal/tui"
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
}

func run(cmd *cobra.Command, args []string) error {
	opts := tui.ModelOpts{
		NoDiscovery:   noDiscovery,
		TopicFile:     topicFile,
		ResumeSession: resume,
		CheapMode:     cheapMode,
	}

	model := tui.NewModel(opts)
	p := tea.NewProgram(model, tea.WithAltScreen())
	_, err := p.Run()
	return err
}
