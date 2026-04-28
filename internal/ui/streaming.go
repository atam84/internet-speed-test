package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"speedtest/core"
)

// ── text / JSON ───────────────────────────────────────────────────────────────

func RunStreamingText(cfg Config) error { return streamingLoop(cfg, false, printStreamingResult) }
func RunStreamingJSON(cfg Config) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return streamingLoop(cfg, true, func(r speedtest.StreamingResult) { enc.Encode(r) })
}

func streamingLoop(cfg Config, quiet bool, display func(speedtest.StreamingResult)) error {
	out := os.Stdout
	if quiet {
		out = os.Stderr
	}

	t := speedtest.NewStreaming()
	var result speedtest.StreamingResult
	var runErr error
	done := make(chan struct{})
	go func() { result, runErr = t.Run(context.Background()); close(done) }()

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
		case speedtest.PhaseDownload:
			fmt.Fprintf(out, "\r  %-16s  %.1f Mbps (%.0f%%)", "download", p.Speed, p.Percent)
		case speedtest.PhaseUpload:
			fmt.Fprintf(out, "\r  %-16s  %.1f Mbps (%.0f%%)", "upload", p.Speed, p.Percent)
		case speedtest.PhasePlatforms:
			fmt.Fprintf(out, "\r  %-16s  checking...", "platforms")
		}
	}
	fmt.Fprintln(out)
	<-done
	if runErr != nil {
		return runErr
	}
	display(result)
	return nil
}

func printStreamingResult(r speedtest.StreamingResult) {
	sep := strings.Repeat("─", 58)
	fmt.Println()
	if r.ISP != "" {
		fmt.Printf("  %s  ·  %s, %s\n", r.ISP, r.City, r.Country)
	}
	fmt.Println("  " + sep)
	fmt.Printf("  %-20s  %.2f Mbps\n", "Download", r.Download)
	fmt.Printf("  %-20s  %.2f Mbps\n", "Upload", r.Upload)
	fmt.Println()

	fmt.Printf("  %-14s  %-18s  %-8s  %s\n", "Platform", "Quality", "Need", "Latency")
	fmt.Println("  " + sep)
	for _, p := range r.Platforms {
		status := "✓"
		if strings.Contains(p.Quality, "insufficient") {
			status = "✗"
		}
		latStr := fmt.Sprintf("%3.0f ms", p.Latency)
		if !p.OK || p.Latency == 0 {
			latStr = "  n/a "
		}
		fmt.Printf("  %-14s  %-18s  %4.0f Mbps  %s  %s\n",
			p.Name, p.Quality, p.MinMbps, latStr, status)
	}
	fmt.Println("  " + sep)
	fmt.Println()
}

// ── TUI ───────────────────────────────────────────────────────────────────────

type streamingModel struct {
	tester   *speedtest.StreamingTester
	cfg      Config
	phase    string
	percent  float64
	download float64
	upload   float64
	platforms []speedtest.StreamingPlatformResult
	isp, city, country string
	done               bool
	err                error
	countdown          int
	runNum             int
}

type streamingProgressMsg speedtest.Progress
type streamingResultMsg speedtest.StreamingResult
type streamingErrMsg struct{ err error }

func waitForStreamingProgress(ch chan speedtest.Progress) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return nil
		}
		return streamingProgressMsg(p)
	}
}

func runStreamingTest(t *speedtest.StreamingTester) tea.Cmd {
	return func() tea.Msg {
		r, err := t.Run(context.Background())
		if err != nil {
			return streamingErrMsg{err}
		}
		return streamingResultMsg(r)
	}
}

func newStreamingModel(cfg Config) streamingModel {
	return streamingModel{tester: speedtest.NewStreaming(), cfg: cfg, runNum: 1}
}

func (m streamingModel) restart() streamingModel {
	return streamingModel{
		tester: speedtest.NewStreaming(), cfg: m.cfg,
		isp: m.isp, city: m.city, country: m.country,
		runNum: m.runNum + 1,
	}
}

func (m streamingModel) Init() tea.Cmd {
	return tea.Batch(runStreamingTest(m.tester), waitForStreamingProgress(m.tester.Progress))
}

func (m streamingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case streamingProgressMsg:
		p := speedtest.Progress(msg)
		m.phase = p.Phase
		m.percent = p.Percent
		if p.Phase == speedtest.PhaseDownload {
			m.download = p.Speed
		}
		if p.Phase == speedtest.PhaseUpload {
			m.upload = p.Speed
		}
		return m, waitForStreamingProgress(m.tester.Progress)
	case streamingResultMsg:
		r := speedtest.StreamingResult(msg)
		m.download = r.Download
		m.upload = r.Upload
		m.platforms = r.Platforms
		m.isp = r.ISP
		m.city = r.City
		m.country = r.Country
		m.done = true
		m.phase = ""
		if m.cfg.Watch {
			m.countdown = m.cfg.Interval
			return m, tickCmd()
		}
		return m, nil
	case streamingErrMsg:
		m.err = msg.err
		m.done = true
		return m, nil
	case countdownMsg:
		if m.countdown > 1 {
			m.countdown--
			return m, tickCmd()
		}
		m = m.restart()
		return m, tea.Batch(runStreamingTest(m.tester), waitForStreamingProgress(m.tester.Progress))
	}
	return m, nil
}

func (m streamingModel) View() string {
	if m.err != nil {
		return fmt.Sprintf("\n  Error: %v\n\n  press q to quit\n", m.err)
	}

	var b strings.Builder
	b.WriteString("\n")
	title := "📺 Streaming Quality Test"
	if m.cfg.Watch && m.runNum > 1 {
		title += fmt.Sprintf("  (run #%d)", m.runNum)
	}
	b.WriteString(titleStyle.Render(title) + "\n")
	if m.isp != "" {
		b.WriteString(metaStyle.Render(fmt.Sprintf("  %s  ·  %s, %s", m.isp, m.city, m.country)) + "\n")
	} else {
		b.WriteString(metaStyle.Render("  Fetching connection info...") + "\n")
	}
	b.WriteString("\n")

	cur := map[string]int{
		speedtest.PhaseMeta:      0,
		speedtest.PhaseDownload:  1,
		speedtest.PhaseUpload:    2,
		speedtest.PhasePlatforms: 3,
	}[m.phase]
	if m.done {
		cur = 99
	}

	b.WriteString(gamingRow(1, cur, m.percent, "Download", func() string {
		return fmt.Sprintf("%.1f Mbps", m.download)
	}, m.download > 0))
	b.WriteString(gamingRow(2, cur, m.percent, "Upload", func() string {
		return fmt.Sprintf("%.1f Mbps", m.upload)
	}, m.upload > 0))
	b.WriteString(gamingRow(3, cur, m.percent, "Platforms", func() string {
		return fmt.Sprintf("%d platforms checked", len(m.platforms))
	}, m.done && len(m.platforms) > 0))

	if m.done && len(m.platforms) > 0 {
		b.WriteString("\n")
		b.WriteString(sepStyle.Render("  "+strings.Repeat("─", 52)) + "\n")
		b.WriteString(dimStyle.Render("  Streaming Quality Assessment") + "\n\n")

		for _, p := range m.platforms {
			name := lipgloss.NewStyle().Width(14).Foreground(lipgloss.Color("#9CA3AF")).Render(p.Name)
			quality := streamingQualityStyle(p).Width(20).Render(p.Quality)
			need := dimStyle.Render(fmt.Sprintf("%4.0fMbps", p.MinMbps))

			latStr := fmt.Sprintf("%3.0fms", p.Latency)
			if !p.OK || p.Latency == 0 {
				latStr = " n/a "
			}
			latency := dimStyle.Render(latStr)

			mark := lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399")).Render("✓")
			if strings.Contains(p.Quality, "insufficient") {
				mark = lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444")).Render("✗")
			}

			b.WriteString(fmt.Sprintf("  %s %s %s  %s  %s\n", name, quality, need, latency, mark))
		}
		b.WriteString("\n")
	}

	if m.done && m.cfg.Watch && m.countdown > 0 {
		b.WriteString(dimStyle.Render(fmt.Sprintf("  Next run in %ds · press q to quit", m.countdown)) + "\n")
	} else if m.done {
		b.WriteString(dimStyle.Render("  Done · press q to exit") + "\n")
	} else {
		b.WriteString(dimStyle.Render("  press q to quit") + "\n")
	}
	return b.String()
}

func streamingQualityStyle(p speedtest.StreamingPlatformResult) lipgloss.Style {
	if !p.OK || strings.Contains(p.Quality, "insufficient") {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444"))
	}
	if strings.Contains(p.Quality, "4K") {
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#34D399"))
	}
	if strings.Contains(p.Quality, "1080p") {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#6EE7B7"))
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24"))
}

func RunStreamingTUI(cfg Config) error {
	p := tea.NewProgram(newStreamingModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
