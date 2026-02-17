package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/iota-uz/warroom/internal/jsonrpc"
	"github.com/spf13/cobra"
)

var stdioCmd = &cobra.Command{
	Use:   "stdio",
	Short: "Start JSON-RPC 2.0 server on stdin/stdout",
	Long:  "Runs a JSON-RPC 2.0 server that reads from stdin and writes to stdout. Used by the Electron desktop app.",
	RunE:  runStdio,
}

func init() {
	rootCmd.AddCommand(stdioCmd)
	stdioCmd.Flags().BoolVar(&cheapMode, "cheap", false, "Use cheaper models for local testing")
}

func runStdio(_ *cobra.Command, _ []string) error {
	// Redirect log output to stderr so it doesn't interfere with JSON-RPC on stdout.
	log.SetOutput(os.Stderr)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals for graceful shutdown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	server := jsonrpc.NewServer(os.Stdin, os.Stdout, jsonrpc.SessionOpts{
		CheapMode: cheapMode,
	})

	return server.Run(ctx)
}
