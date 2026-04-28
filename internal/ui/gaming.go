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

func RunGamingText(cfg Config) error   { return gamingLoop(cfg, false, printGamingResult) }
func RunGamingJSON(cfg Config) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return gamingLoop(cfg, true, func(r speedtest.GamingResult) { enc.Encode(r) })
}

func gamingLoop(cfg Config, quiet bool, display func(speedtest.GamingResult)) error {
	out := os.Stdout
	if quiet {
		out = os.Stderr
	}

	t := speedtest.NewGaming()
	var result speedtest.GamingResult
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
		case speedtest.PhasePing:
			fmt.Fprintf(out, "\r  %-16s  %.1f ms (%.0f%%)", "ping", p.Speed, p.Percent)
		case speedtest.PhaseServers:
			fmt.Fprintf(out, "\r  %-16s  testing...", "game servers")
		case speedtest.PhaseBufferbloat:
			fmt.Fprintf(out, "\r  %-16s  %.0f%%", "bufferbloat", p.Percent)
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

func printGamingResult(r speedtest.GamingResult) {
	sep := strings.Repeat("─", 52)
	fmt.Println()
	if r.ISP != "" {
		fmt.Printf("  %s  ·  %s, %s\n", r.ISP, r.City, r.Country)
	}
	fmt.Println("  " + sep)

	fmt.Printf("  %-22s  %.2f ms\n", "Ping", r.Ping)
	fmt.Printf("  %-22s  %.2f ms\n", "Jitter", r.Jitter)
	fmt.Printf("  %-22s  %.1f%%\n", "Packet loss", r.PacketLoss)
	fmt.Printf("  %-22s  +%.0f ms\n", "Bufferbloat", r.Bufferbloat)
	fmt.Println()

	fmt.Println("  Game Server Latency")
	fmt.Println("  " + sep)
	for _, s := range r.Servers {
		status := "✓"
		if !s.OK {
			status = "✗"
		}
		fmt.Printf("  %-18s  %3.0f ms  %s\n", s.Name, s.Latency, status)
	}
	fmt.Println("  " + sep)

	fmt.Printf("  %-22s  %s  (%s)\n\n", "Gaming Grade", r.Grade, speedtest.GradeLabel(r.Grade))

	fmt.Println("  Why:")
	for _, c := range r.Causes {
		fmt.Printf("  · %s\n", c)
	}
	fmt.Println()

	fmt.Println("  Suitability:")
	for _, s := range r.Suitability {
		mark := "✓"
		if !s.OK {
			mark = "✗"
		}
		fmt.Printf("  %s %s\n", mark, s.Label)
	}
	fmt.Println()
}

// ── TUI ───────────────────────────────────────────────────────────────────────

type gamingModel struct {
	tester  *speedtest.GamingTester
	cfg     Config
	phase   string
	percent float64

	ping    float64
	jitter  float64
	loss    float64
	bb      float64
	servers []speedtest.GameServer
	grade   string
	causes  []string
	suit    []speedtest.GamingSuitability

	isp, city, country string
	done               bool
	err                error
	countdown          int
	runNum             int
}

type gamingProgressMsg speedtest.Progress
type gamingResultMsg speedtest.GamingResult
type gamingErrMsg struct{ err error }

func waitForGamingProgress(ch chan speedtest.Progress) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return nil
		}
		return gamingProgressMsg(p)
	}
}

func runGamingTest(t *speedtest.GamingTester) tea.Cmd {
	return func() tea.Msg {
		r, err := t.Run(context.Background())
		if err != nil {
			return gamingErrMsg{err}
		}
		return gamingResultMsg(r)
	}
}

func newGamingModel(cfg Config) gamingModel {
	return gamingModel{tester: speedtest.NewGaming(), cfg: cfg, runNum: 1}
}

func (m gamingModel) restart() gamingModel {
	return gamingModel{
		tester: speedtest.NewGaming(), cfg: m.cfg,
		isp: m.isp, city: m.city, country: m.country,
		runNum: m.runNum + 1,
	}
}

func (m gamingModel) Init() tea.Cmd {
	return tea.Batch(runGamingTest(m.tester), waitForGamingProgress(m.tester.Progress))
}

func (m gamingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case gamingProgressMsg:
		p := speedtest.Progress(msg)
		m.phase = p.Phase
		m.percent = p.Percent
		if p.Phase == speedtest.PhasePing {
			m.ping = p.Speed
		}
		if p.Phase == speedtest.PhaseBufferbloat {
			m.bb = p.Speed
		}
		return m, waitForGamingProgress(m.tester.Progress)
	case gamingResultMsg:
		r := speedtest.GamingResult(msg)
		m.ping = r.Ping
		m.jitter = r.Jitter
		m.loss = r.PacketLoss
		m.bb = r.Bufferbloat
		m.servers = r.Servers
		m.grade = r.Grade
		m.causes = r.Causes
		m.suit = r.Suitability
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
	case gamingErrMsg:
		m.err = msg.err
		m.done = true
		return m, nil
	case countdownMsg:
		if m.countdown > 1 {
			m.countdown--
			return m, tickCmd()
		}
		m = m.restart()
		return m, tea.Batch(runGamingTest(m.tester), waitForGamingProgress(m.tester.Progress))
	}
	return m, nil
}

func (m gamingModel) View() string {
	if m.err != nil {
		return fmt.Sprintf("\n  Error: %v\n\n  press q to quit\n", m.err)
	}

	var b strings.Builder
	b.WriteString("\n")
	title := "🎮 Gaming Connectivity Test"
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
		speedtest.PhaseMeta:        0,
		speedtest.PhasePing:        1,
		speedtest.PhaseServers:     2,
		speedtest.PhaseBufferbloat: 3,
	}[m.phase]
	if m.done {
		cur = 99
	}

	// Ping row
	b.WriteString(gamingRow(1, cur, m.percent, "Ping", func() string {
		if m.done {
			return fmt.Sprintf("%.1fms  ±%.1fms  %.1f%% loss", m.ping, m.jitter, m.loss)
		}
		return fmt.Sprintf("%.1f ms", m.ping)
	}, m.ping > 0))

	// Servers row
	b.WriteString(gamingRow(2, cur, m.percent, "Game servers", func() string {
		if m.done {
			return fmt.Sprintf("%d servers tested", len(m.servers))
		}
		return "measuring..."
	}, m.done && len(m.servers) > 0))

	// Bufferbloat row
	b.WriteString(gamingRow(3, cur, m.percent, "Bufferbloat", func() string {
		return fmt.Sprintf("+%.0f ms", m.bb)
	}, m.bb > 0 || m.done))

	// Server table
	if m.done && len(m.servers) > 0 {
		b.WriteString("\n")
		b.WriteString(sepStyle.Render("  "+strings.Repeat("─", 44)) + "\n")
		b.WriteString(dimStyle.Render("  Game Server Latency") + "\n")

		maxLat := 1.0
		for _, s := range m.servers {
			if s.Latency > maxLat {
				maxLat = s.Latency
			}
		}
		for _, s := range m.servers {
			name := lipgloss.NewStyle().Width(14).Render(s.Name)
			barLen := int(s.Latency / maxLat * 16)
			bar := doneBar.Render(strings.Repeat("█", barLen) + strings.Repeat("░", 16-barLen))
			mark := dimStyle.Render("✓")
			if !s.OK {
				mark = lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444")).Render("✗")
			}
			val := lipgloss.NewStyle().Bold(true).Width(8).Foreground(lipgloss.Color("#D1FAE5")).Render(fmt.Sprintf("%3.0fms", s.Latency))
			b.WriteString(fmt.Sprintf("  %s %s  %s %s\n", name, bar, val, mark))
		}

		b.WriteString(sepStyle.Render("  "+strings.Repeat("─", 44)) + "\n\n")

		// Grade
		gs := gradeStyle(m.grade)
		b.WriteString(fmt.Sprintf("  %s  %s  %s\n\n",
			dimStyle.Render("Gaming Grade"),
			gs.Render(m.grade),
			gs.Faint(true).Render(speedtest.GradeLabel(m.grade)),
		))

		// Causes
		if len(m.causes) > 0 {
			b.WriteString(dimStyle.Render("  Why:") + "\n")
			for _, c := range m.causes {
				b.WriteString(fmt.Sprintf("  %s %s\n", dimStyle.Render("·"), lipgloss.NewStyle().Foreground(lipgloss.Color("#E5E7EB")).Render(c)))
			}
			b.WriteString("\n")
		}

		// Suitability
		b.WriteString(dimStyle.Render("  Suitability:") + "\n")
		for _, s := range m.suit {
			if s.OK {
				b.WriteString(fmt.Sprintf("  %s %s\n",
					lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399")).Render("✓"),
					lipgloss.NewStyle().Foreground(lipgloss.Color("#D1FAE5")).Render(s.Label),
				))
			} else {
				b.WriteString(fmt.Sprintf("  %s %s\n",
					lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444")).Render("✗"),
					dimStyle.Render(s.Label),
				))
			}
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

func gamingRow(rowIdx, curIdx int, percent float64, label string, value func() string, hasValue bool) string {
	lbl := lipgloss.NewStyle().Width(14).Foreground(lipgloss.Color("#9CA3AF")).Render(label)
	var bar, val string
	switch {
	case curIdx < rowIdx:
		bar = pendingBar.Render(strings.Repeat("░", barW))
		val = dimStyle.Render("---")
	case curIdx == rowIdx:
		bar = activeBar.Render(progressBar(percent, barW))
		if hasValue {
			val = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#E5E7EB")).Render(value())
		} else {
			val = dimStyle.Render("...")
		}
	default:
		bar = doneBar.Render(strings.Repeat("█", barW))
		val = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#D1FAE5")).Render(value())
	}
	return fmt.Sprintf("  %s %s  %s\n", lbl, bar, val)
}

func RunGamingTUI(cfg Config) error {
	p := tea.NewProgram(newGamingModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
