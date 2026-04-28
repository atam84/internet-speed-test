package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"speedtest/core"
)

type Config struct {
	Watch    bool
	Interval int
}

func RunText(cfg Config) error {
	return runLoop(cfg, false, printResult)
}

func RunJSON(cfg Config) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return runLoop(cfg, true, func(r speedtest.Result, run int) {
		enc.Encode(r)
	})
}

func runLoop(cfg Config, quiet bool, display func(speedtest.Result, int)) error {
	for run := 1; ; run++ {
		result, err := runOnce(quiet, run)
		if err != nil {
			return err
		}
		display(result, run)

		if !cfg.Watch {
			break
		}
		out := os.Stdout
		if quiet {
			out = os.Stderr
		}
		for s := cfg.Interval; s > 0; s-- {
			fmt.Fprintf(out, "\r  Next run in %2ds... (Ctrl+C to stop)  ", s)
			time.Sleep(time.Second)
		}
		fmt.Fprintln(out)
	}
	return nil
}

func runOnce(quiet bool, run int) (speedtest.Result, error) {
	t := speedtest.New()

	var result speedtest.Result
	var runErr error
	done := make(chan struct{})

	go func() {
		result, runErr = t.Run(context.Background())
		close(done)
	}()

	out := os.Stdout
	if quiet {
		out = os.Stderr
	}

	var lastPhase string
	for p := range t.Progress {
		if p.Phase == speedtest.PhaseMeta {
			continue
		}
		if p.Phase != lastPhase {
			if lastPhase != "" {
				fmt.Fprintln(out)
			}
			lastPhase = p.Phase
		}
		switch p.Phase {
		case speedtest.PhasePing:
			fmt.Fprintf(out, "\r  %-14s  %.1f ms (%.0f%%)", "ping", p.Speed, p.Percent)
		case speedtest.PhaseDNS:
			fmt.Fprintf(out, "\r  %-14s  %.0f%%", "dns", p.Percent)
		case speedtest.PhaseDownload:
			fmt.Fprintf(out, "\r  %-14s  %.1f Mbps (%.0f%%)", "download", p.Speed, p.Percent)
		case speedtest.PhaseUpload:
			fmt.Fprintf(out, "\r  %-14s  %.1f Mbps (%.0f%%)", "upload", p.Speed, p.Percent)
		case speedtest.PhaseBufferbloat:
			fmt.Fprintf(out, "\r  %-14s  %.0f%%", "bufferbloat", p.Percent)
		}
	}
	fmt.Fprintln(out)
	<-done

	return result, runErr
}

func printResult(r speedtest.Result, run int) {
	sep := strings.Repeat("─", 48)
	fmt.Println()

	if run > 1 {
		fmt.Printf("  Run #%d · %s\n", run, r.Timestamp.Format("15:04:05"))
	}

	if r.ISP != "" {
		fmt.Printf("  %s  ·  %s, %s\n", r.ISP, r.City, r.Country)
	}
	fmt.Println("  " + sep)

	fmt.Printf("  %-20s  %s\n", "Ping", fmt.Sprintf("%.2f ms", r.Ping))
	fmt.Printf("  %-20s  %s\n", "Jitter", fmt.Sprintf("%.2f ms", r.Jitter))
	fmt.Printf("  %-20s  %s\n", "Packet loss", fmt.Sprintf("%.1f%%", r.PacketLoss))
	fmt.Println()
	fmt.Printf("  %-20s  %s\n", "DNS (system)", fmt.Sprintf("%.0f ms", r.DNS.System))
	fmt.Printf("  %-20s  %s\n", "DNS (1.1.1.1)", fmt.Sprintf("%.0f ms", r.DNS.Cloudflare))
	fmt.Printf("  %-20s  %s\n", "DNS (8.8.8.8)", fmt.Sprintf("%.0f ms", r.DNS.Google))
	fmt.Println()
	fmt.Printf("  %-20s  %s\n", "Download", fmt.Sprintf("%.2f Mbps", r.Download))
	fmt.Printf("  %-20s  %s\n", "Upload", fmt.Sprintf("%.2f Mbps", r.Upload))
	fmt.Println()
	fmt.Printf("  %-20s  %s\n", "Bufferbloat", fmt.Sprintf("+%.0f ms", r.Bufferbloat))
	fmt.Println("  " + sep)
	fmt.Printf("  %-20s  %s  (%s)\n", "Grade", r.Grade, speedtest.GradeLabel(r.Grade))
	fmt.Println()

	if len(r.Causes) > 0 {
		fmt.Println("  Why:")
		for _, c := range r.Causes {
			fmt.Printf("  · [%s] %s — %s\n", c.Grade, c.Metric, c.Reason)
		}
		fmt.Println()
	}
}
