package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"speedtest/core"
)

// ── styles ────────────────────────────────────────────────────────────────────

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	metaStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4B5563"))
	sepStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#374151"))

	activeBar   = lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA"))
	doneBar     = lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399"))
	pendingBar  = lipgloss.NewStyle().Foreground(lipgloss.Color("#1F2937"))

	labelW   = 13
	barW     = 22
	sparkLen = 22
	sparkRune = []rune("▁▂▃▄▅▆▇█")
)

// ── grade colours ─────────────────────────────────────────────────────────────

func gradeStyle(g string) lipgloss.Style {
	colors := map[string]string{
		"A": "#34D399", "B": "#6EE7B7",
		"C": "#FBBF24", "D": "#F97316", "F": "#EF4444",
	}
	c, ok := colors[g]
	if !ok {
		c = "#9CA3AF"
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c))
}

func bbColor(ms float64) lipgloss.Style {
	switch {
	case ms < 5:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399"))
	case ms < 30:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#6EE7B7"))
	case ms < 60:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24"))
	case ms < 200:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#F97316"))
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#EF4444"))
	}
}

// ── model ─────────────────────────────────────────────────────────────────────

// phaseOrder maps each phase to its step index (1-based, 0 = meta).
var phaseOrder = map[string]int{
	speedtest.PhaseMeta:        0,
	speedtest.PhasePing:        1,
	speedtest.PhaseDNS:         2,
	speedtest.PhaseDownload:    3,
	speedtest.PhaseUpload:      4,
	speedtest.PhaseBufferbloat: 5,
}

type tuiModel struct {
	tester  *speedtest.Tester
	cfg     Config
	runNum  int

	// current progress
	phase   string
	percent float64

	// per-metric live values
	ping        float64
	jitter      float64
	packetLoss  float64
	download    float64
	upload      float64
	bufferbloat float64
	dns         speedtest.DNSResult

	// connection info
	isp, city, country string

	// sparkline samples (download + upload speeds)
	samples []float64

	// state
	grade     string
	result    *speedtest.Result // stored for grade causes
	done      bool
	err       error
	countdown int
}

type (
	progressMsg  speedtest.Progress
	resultMsg    speedtest.Result
	tuiErrMsg    struct{ err error }
	countdownMsg struct{}
)

func waitForProgress(ch chan speedtest.Progress) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return nil
		}
		return progressMsg(p)
	}
}

func runTest(t *speedtest.Tester) tea.Cmd {
	return func() tea.Msg {
		result, err := t.Run(context.Background())
		if err != nil {
			return tuiErrMsg{err}
		}
		return resultMsg(result)
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(_ time.Time) tea.Msg { return countdownMsg{} })
}

func newTUIModel(cfg Config) tuiModel {
	return tuiModel{tester: speedtest.New(), cfg: cfg, runNum: 1}
}

func (m tuiModel) restart() tuiModel {
	return tuiModel{
		tester:  speedtest.New(),
		cfg:     m.cfg,
		runNum:  m.runNum + 1,
		isp:     m.isp,
		city:    m.city,
		country: m.country,
	}
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(runTest(m.tester), waitForProgress(m.tester.Progress))
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

	case progressMsg:
		p := speedtest.Progress(msg)
		m.phase = p.Phase
		m.percent = p.Percent
		switch p.Phase {
		case speedtest.PhasePing:
			m.ping = p.Speed
		case speedtest.PhaseDownload:
			m.download = p.Speed
			if p.Speed > 0 {
				m.samples = append(m.samples, p.Speed)
			}
		case speedtest.PhaseUpload:
			m.upload = p.Speed
			if p.Speed > 0 {
				m.samples = append(m.samples, p.Speed)
			}
		case speedtest.PhaseBufferbloat:
			m.bufferbloat = p.Speed
		}
		return m, waitForProgress(m.tester.Progress)

	case resultMsg:
		r := speedtest.Result(msg)
		m.ping = r.Ping
		m.jitter = r.Jitter
		m.packetLoss = r.PacketLoss
		m.download = r.Download
		m.upload = r.Upload
		m.bufferbloat = r.Bufferbloat
		m.dns = r.DNS
		m.grade = r.Grade
		m.isp = r.ISP
		m.city = r.City
		m.country = r.Country
		m.result = &r
		m.done = true
		m.phase = ""
		if m.cfg.Watch {
			m.countdown = m.cfg.Interval
			return m, tickCmd()
		}
		return m, nil

	case tuiErrMsg:
		m.err = msg.err
		m.done = true
		return m, nil

	case countdownMsg:
		if m.countdown > 1 {
			m.countdown--
			return m, tickCmd()
		}
		// restart
		m = m.restart()
		return m, tea.Batch(runTest(m.tester), waitForProgress(m.tester.Progress))
	}
	return m, nil
}

// ── view ──────────────────────────────────────────────────────────────────────

func (m tuiModel) View() string {
	if m.err != nil {
		return fmt.Sprintf("\n  Error: %v\n\n  press q to quit\n", m.err)
	}

	var b strings.Builder
	b.WriteString("\n")

	title := "⚡ Internet Speed Test"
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

	cur := phaseOrder[m.phase]
	if m.done {
		cur = 99
	}

	// Ping row  (shows jitter inline when complete)
	b.WriteString(m.renderRow(1, cur, "Ping", func() string {
		s := fmt.Sprintf("%.1f ms", m.ping)
		if m.done {
			s += dimStyle.Render(fmt.Sprintf("  ±%.1f ms  %.1f%% loss", m.jitter, m.packetLoss))
		}
		return s
	}, m.ping > 0))

	// DNS row
	b.WriteString(m.renderRow(2, cur, "DNS", func() string {
		if m.dns.System == 0 && !m.done {
			return dimStyle.Render("measuring...")
		}
		return fmt.Sprintf("sys %dms  CF %dms  G %dms",
			int(m.dns.System), int(m.dns.Cloudflare), int(m.dns.Google))
	}, m.dns.System > 0 || m.done))

	// Download row
	b.WriteString(m.renderRow(3, cur, "Download", func() string {
		return fmt.Sprintf("%.1f Mbps", m.download)
	}, m.download > 0))

	// Upload row
	b.WriteString(m.renderRow(4, cur, "Upload", func() string {
		return fmt.Sprintf("%.1f Mbps", m.upload)
	}, m.upload > 0))

	// Bufferbloat row
	b.WriteString(m.renderRow(5, cur, "Bufferbloat", func() string {
		v := fmt.Sprintf("+%.0f ms", m.bufferbloat)
		if m.done {
			return bbColor(m.bufferbloat).Render(v)
		}
		return v
	}, m.bufferbloat > 0 || (m.done && m.phase == "")))

	// Sparkline
	if len(m.samples) > 0 {
		b.WriteString("\n")
		b.WriteString(fmt.Sprintf("  %s  %s\n",
			dimStyle.Render("speed "),
			lipgloss.NewStyle().Foreground(lipgloss.Color("#818CF8")).Render(sparkline(m.samples, sparkLen)),
		))
	}

	// Grade + causes
	b.WriteString("\n")
	if m.done && m.grade != "" {
		gs := gradeStyle(m.grade)
		b.WriteString(fmt.Sprintf("  %s  %s  %s\n",
			dimStyle.Render("Grade"),
			gs.Render(m.grade),
			gs.Faint(true).Render(speedtest.GradeLabel(m.grade)),
		))

		if m.result != nil && len(m.result.Causes) > 0 {
			b.WriteString("\n")
			b.WriteString(dimStyle.Render("  Why:") + "\n")
			for _, c := range m.result.Causes {
				line := fmt.Sprintf("[%s] %s — %s", c.Grade, c.Metric, c.Reason)
				b.WriteString(fmt.Sprintf("  %s %s\n",
					dimStyle.Render("·"),
					lipgloss.NewStyle().Foreground(lipgloss.Color("#E5E7EB")).Render(line),
				))
			}
		}

		b.WriteString("\n")
		b.WriteString(sepStyle.Render("  "+strings.Repeat("─", 46)) + "\n")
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

// renderRow builds a single metric row.
func (m tuiModel) renderRow(rowIdx, curIdx int, label string, value func() string, hasValue bool) string {
	lbl := lipgloss.NewStyle().Width(labelW).Foreground(lipgloss.Color("#9CA3AF")).Render(label)

	var bar, val string
	switch {
	case curIdx < rowIdx:
		bar = pendingBar.Render(strings.Repeat("░", barW))
		val = dimStyle.Render("---")
	case curIdx == rowIdx:
		bar = activeBar.Render(progressBar(m.percent, barW))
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

// ── helpers ───────────────────────────────────────────────────────────────────

func progressBar(percent float64, width int) string {
	filled := int(percent / 100 * float64(width))
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func sparkline(vals []float64, maxLen int) string {
	if len(vals) > maxLen {
		vals = vals[len(vals)-maxLen:]
	}
	var maxV float64
	for _, v := range vals {
		if v > maxV {
			maxV = v
		}
	}
	if maxV == 0 {
		return ""
	}
	var sb strings.Builder
	for _, v := range vals {
		idx := int(v / maxV * float64(len(sparkRune)-1))
		if idx >= len(sparkRune) {
			idx = len(sparkRune) - 1
		}
		sb.WriteRune(sparkRune[idx])
	}
	return sb.String()
}

func RunTUI(cfg Config) error {
	p := tea.NewProgram(newTUIModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
