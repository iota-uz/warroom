package main

import (
	"os"
	"strings"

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
	topic       string
	topicFile   string
	noDiscovery bool
	resume      string
)

var rootCmd = &cobra.Command{
	Use:   "warroom [topic]",
	Short: "War Room — 6-model strategy debate TUI",
	Long:  "Run a multi-LLM strategy debate. Optional positional topic; use flags for topic file, no-discovery, or resume.",
	Args:  cobra.MaximumNArgs(1),
	RunE:  run,
}

func init() {
	rootCmd.Flags().StringVar(&topic, "topic", "", "Topic or mission (alternative to positional)")
	rootCmd.Flags().StringVar(&topicFile, "topic-file", "", "Load debate brief from file (skip discovery)")
	rootCmd.Flags().BoolVar(&noDiscovery, "no-discovery", false, "Use topic as-is without Opus interview")
	rootCmd.Flags().StringVar(&resume, "resume", "", "Resume session: session ID (e.g. 20260209_123456) or 'latest'")
}

func run(cmd *cobra.Command, args []string) error {
	opts := tui.ModelOpts{
		Topic:        topic,
		NoDiscovery:  noDiscovery,
		TopicFile:    topicFile,
		ResumeSession: resume,
	}
	if opts.Topic == "" && len(args) > 0 {
		opts.Topic = strings.TrimSpace(strings.Join(args, " "))
	}

	model := tui.NewModel(opts)
	p := tea.NewProgram(model, tea.WithAltScreen())
	_, err := p.Run()
	return err
}
