package main

import (
	"fmt"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
	"speedtest/internal/ui"
)

func main() {
	var (
		textMode bool
		tuiMode  bool
		jsonMode bool
		watch    bool
		interval int
	)

	addFlags := func(cmd *cobra.Command) {
		cmd.Flags().BoolVar(&textMode, "text", false, "plain text output")
		cmd.Flags().BoolVar(&tuiMode, "tui", false, "TUI mode with live progress")
		cmd.Flags().BoolVar(&jsonMode, "json", false, "JSON output (one object per run)")
		cmd.Flags().BoolVar(&watch, "watch", false, "run continuously")
		cmd.Flags().IntVar(&interval, "interval", 60, "seconds between runs in watch mode")
	}

	modeFor := func(runTUI, runText, runJSON func(ui.Config) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			cfg := ui.Config{Watch: watch, Interval: interval}
			switch {
			case jsonMode:
				return runJSON(cfg)
			case textMode:
				return runText(cfg)
			case tuiMode:
				return runTUI(cfg)
			case isatty.IsTerminal(os.Stdout.Fd()):
				return runTUI(cfg)
			default:
				return runText(cfg)
			}
		}
	}

	// ── root: full standard test ─────────────────────────────────────────────
	root := &cobra.Command{
		Use:   "speedtest",
		Short: "Internet connection speed test",
		Long:  "Test your connection: ping, jitter, packet loss, DNS, download, upload, bufferbloat.",
		RunE:  modeFor(ui.RunTUI, ui.RunText, ui.RunJSON),
	}
	addFlags(root)

	// ── gaming subcommand ────────────────────────────────────────────────────
	gaming := &cobra.Command{
		Use:   "gaming",
		Short: "Gaming connectivity test — latency, jitter, bufferbloat + game server pings",
		RunE:  modeFor(ui.RunGamingTUI, ui.RunGamingText, ui.RunGamingJSON),
	}
	addFlags(gaming)

	// ── streaming subcommand ─────────────────────────────────────────────────
	streaming := &cobra.Command{
		Use:   "streaming",
		Short: "Streaming quality test — download speed mapped to platform quality levels",
		RunE:  modeFor(ui.RunStreamingTUI, ui.RunStreamingText, ui.RunStreamingJSON),
	}
	addFlags(streaming)

	root.AddCommand(gaming, streaming)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
