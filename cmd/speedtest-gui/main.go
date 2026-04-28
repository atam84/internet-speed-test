package main

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"speedtest/core"
)

func main() {
	a := app.NewWithID("com.speedtest.gui")
	a.Settings().SetTheme(theme.DarkTheme())

	w := a.NewWindow("⚡ Internet Speed Test")
	w.Resize(fyne.NewSize(660, 760))

	tabs := container.NewAppTabs(
		container.NewTabItem("Standard", buildStdTab()),
		container.NewTabItem("Gaming", buildGameTab()),
		container.NewTabItem("Streaming", buildStreamTab()),
	)
	tabs.SetTabLocation(container.TabLocationTop)

	w.SetContent(tabs)
	w.ShowAndRun()
}

// ── helpers ───────────────────────────────────────────────────────────────────

func boldLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.TextStyle = fyne.TextStyle{Bold: true}
	return l
}

func monoLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.TextStyle = fyne.TextStyle{Monospace: true}
	return l
}

// ── Standard Test ─────────────────────────────────────────────────────────────

type stdState struct {
	mu      sync.Mutex
	running bool

	runBtn               *widget.Button
	prog                 *widget.ProgressBar
	status               *widget.Label
	isp                  *widget.Label
	dlVal, ulVal         *widget.Label
	pingVal, jitterVal   *widget.Label
	lossVal, bbVal       *widget.Label
	dnsSys, dnsCF, dnsG *widget.Label
	gradeVal             *widget.Label
	causesLbl            *widget.Label
}

func buildStdTab() fyne.CanvasObject {
	s := &stdState{}
	s.prog = widget.NewProgressBar()
	s.status = widget.NewLabel("Press Run to start the test")
	s.isp = widget.NewLabel("")

	s.dlVal = boldLabel("—")
	s.ulVal = boldLabel("—")
	s.pingVal = boldLabel("—")
	s.jitterVal = boldLabel("—")
	s.lossVal = boldLabel("—")
	s.bbVal = boldLabel("—")
	s.dnsSys = boldLabel("—")
	s.dnsCF = boldLabel("—")
	s.dnsG = boldLabel("—")
	s.gradeVal = boldLabel("—")
	s.causesLbl = widget.NewLabel("")
	s.causesLbl.Wrapping = fyne.TextWrapWord

	s.runBtn = widget.NewButton("▶  Run Speed Test", func() { go s.run() })
	s.runBtn.Importance = widget.HighImportance

	form := widget.NewForm(
		widget.NewFormItem("Download", s.dlVal),
		widget.NewFormItem("Upload", s.ulVal),
		widget.NewFormItem("Ping", s.pingVal),
		widget.NewFormItem("Jitter", s.jitterVal),
		widget.NewFormItem("Packet Loss", s.lossVal),
		widget.NewFormItem("Bufferbloat", s.bbVal),
		widget.NewFormItem("DNS – System", s.dnsSys),
		widget.NewFormItem("DNS – Cloudflare", s.dnsCF),
		widget.NewFormItem("DNS – Google", s.dnsG),
	)

	return container.NewScroll(container.NewVBox(
		s.runBtn,
		s.prog,
		s.status,
		widget.NewSeparator(),
		s.isp,
		widget.NewSeparator(),
		form,
		widget.NewSeparator(),
		container.NewHBox(widget.NewLabel("Grade:"), s.gradeVal),
		s.causesLbl,
	))
}

func (s *stdState) run() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	fyne.Do(func() {
		s.runBtn.Disable()
		s.prog.SetValue(0)
		s.status.SetText("Starting…")
		s.causesLbl.SetText("")
	})

	t := speedtest.New()
	var result speedtest.Result
	var runErr error
	done := make(chan struct{})
	go func() { result, runErr = t.Run(context.Background()); close(done) }()

	phaseBase := map[string]float64{
		speedtest.PhasePing:        0,
		speedtest.PhaseDNS:         0.20,
		speedtest.PhaseDownload:    0.35,
		speedtest.PhaseUpload:      0.65,
		speedtest.PhaseBufferbloat: 0.85,
	}
	phaseEnd := map[string]float64{
		speedtest.PhasePing:        0.20,
		speedtest.PhaseDNS:         0.35,
		speedtest.PhaseDownload:    0.65,
		speedtest.PhaseUpload:      0.85,
		speedtest.PhaseBufferbloat: 1.00,
	}

	for p := range t.Progress {
		p := p
		if p.Phase == speedtest.PhaseMeta {
			fyne.Do(func() { s.status.SetText("Fetching connection info…") })
			continue
		}
		base := phaseBase[p.Phase]
		end := phaseEnd[p.Phase]
		prog := base + (end-base)*(p.Percent/100)

		fyne.Do(func() {
			s.prog.SetValue(prog)
			switch p.Phase {
			case speedtest.PhasePing:
				s.status.SetText(fmt.Sprintf("Ping: %.1f ms (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					s.pingVal.SetText(fmt.Sprintf("%.1f ms", p.Speed))
				}
			case speedtest.PhaseDNS:
				s.status.SetText(fmt.Sprintf("DNS: %.0f%%", p.Percent))
			case speedtest.PhaseDownload:
				s.status.SetText(fmt.Sprintf("Download: %.1f Mbps (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					s.dlVal.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
			case speedtest.PhaseUpload:
				s.status.SetText(fmt.Sprintf("Upload: %.1f Mbps (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					s.ulVal.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
			case speedtest.PhaseBufferbloat:
				s.status.SetText(fmt.Sprintf("Bufferbloat: %.0f%%", p.Percent))
			}
		})
	}

	<-done

	s.mu.Lock()
	s.running = false
	s.mu.Unlock()

	if runErr != nil {
		fyne.Do(func() {
			s.status.SetText("Error: " + runErr.Error())
			s.prog.SetValue(0)
			s.runBtn.Enable()
		})
		return
	}

	var causeText string
	var lines []string
	for _, c := range result.Causes {
		if c.Grade != "A" {
			lines = append(lines, fmt.Sprintf("· [%s] %s — %s", c.Grade, c.Metric, c.Reason))
		}
	}
	if len(lines) == 0 {
		causeText = "✓ All metrics are excellent!"
	} else {
		causeText = "Why:\n" + strings.Join(lines, "\n")
	}

	isp := ""
	if result.ISP != "" {
		isp = fmt.Sprintf("%s  ·  %s, %s", result.ISP, result.City, result.Country)
	}

	fyne.Do(func() {
		s.prog.SetValue(1)
		s.status.SetText("Complete!")
		s.isp.SetText(isp)
		s.dlVal.SetText(fmt.Sprintf("%.2f Mbps", result.Download))
		s.ulVal.SetText(fmt.Sprintf("%.2f Mbps", result.Upload))
		s.pingVal.SetText(fmt.Sprintf("%.2f ms", result.Ping))
		s.jitterVal.SetText(fmt.Sprintf("%.2f ms", result.Jitter))
		s.lossVal.SetText(fmt.Sprintf("%.1f%%", result.PacketLoss))
		s.bbVal.SetText(fmt.Sprintf("+%.0f ms", result.Bufferbloat))
		s.dnsSys.SetText(fmt.Sprintf("%.0f ms", result.DNS.System))
		s.dnsCF.SetText(fmt.Sprintf("%.0f ms", result.DNS.Cloudflare))
		s.dnsG.SetText(fmt.Sprintf("%.0f ms", result.DNS.Google))
		s.gradeVal.SetText(fmt.Sprintf("%s  —  %s", result.Grade, speedtest.GradeLabel(result.Grade)))
		s.causesLbl.SetText(causeText)
		s.runBtn.Enable()
	})
}

// ── Gaming Test ───────────────────────────────────────────────────────────────

type gameState struct {
	mu      sync.Mutex
	running bool

	runBtn     *widget.Button
	prog       *widget.ProgressBar
	status     *widget.Label
	isp        *widget.Label
	pingVal    *widget.Label
	jitterVal  *widget.Label
	lossVal    *widget.Label
	bbVal      *widget.Label
	gradeVal   *widget.Label
	serversLbl *widget.Label
	causesLbl  *widget.Label
	suitLbl    *widget.Label
}

func buildGameTab() fyne.CanvasObject {
	g := &gameState{}
	g.prog = widget.NewProgressBar()
	g.status = widget.NewLabel("Press Run to start the gaming test")
	g.isp = widget.NewLabel("")

	g.pingVal = boldLabel("—")
	g.jitterVal = boldLabel("—")
	g.lossVal = boldLabel("—")
	g.bbVal = boldLabel("—")
	g.gradeVal = boldLabel("—")
	g.serversLbl = monoLabel("")
	g.causesLbl = widget.NewLabel("")
	g.causesLbl.Wrapping = fyne.TextWrapWord
	g.suitLbl = widget.NewLabel("")

	g.runBtn = widget.NewButton("▶  Run Gaming Test", func() { go g.run() })
	g.runBtn.Importance = widget.HighImportance

	form := widget.NewForm(
		widget.NewFormItem("Ping", g.pingVal),
		widget.NewFormItem("Jitter", g.jitterVal),
		widget.NewFormItem("Packet Loss", g.lossVal),
		widget.NewFormItem("Bufferbloat", g.bbVal),
	)

	return container.NewScroll(container.NewVBox(
		g.runBtn,
		g.prog,
		g.status,
		widget.NewSeparator(),
		g.isp,
		widget.NewSeparator(),
		form,
		widget.NewSeparator(),
		widget.NewLabel("Game Server Latency"),
		g.serversLbl,
		widget.NewSeparator(),
		container.NewHBox(widget.NewLabel("Grade:"), g.gradeVal),
		g.causesLbl,
		widget.NewSeparator(),
		widget.NewLabel("Suitability"),
		g.suitLbl,
	))
}

func (g *gameState) run() {
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return
	}
	g.running = true
	g.mu.Unlock()

	fyne.Do(func() {
		g.runBtn.Disable()
		g.prog.SetValue(0)
		g.status.SetText("Starting…")
		g.serversLbl.SetText("")
		g.causesLbl.SetText("")
		g.suitLbl.SetText("")
	})

	t := speedtest.NewGaming()
	var result speedtest.GamingResult
	var runErr error
	done := make(chan struct{})
	go func() { result, runErr = t.Run(context.Background()); close(done) }()

	phaseBase := map[string]float64{
		speedtest.PhasePing:        0,
		speedtest.PhaseServers:     0.30,
		speedtest.PhaseBufferbloat: 0.70,
	}
	phaseEnd := map[string]float64{
		speedtest.PhasePing:        0.30,
		speedtest.PhaseServers:     0.70,
		speedtest.PhaseBufferbloat: 1.00,
	}

	for p := range t.Progress {
		p := p
		if p.Phase == speedtest.PhaseMeta {
			fyne.Do(func() { g.status.SetText("Fetching connection info…") })
			continue
		}
		base := phaseBase[p.Phase]
		end := phaseEnd[p.Phase]
		prog := base + (end-base)*(p.Percent/100)

		fyne.Do(func() {
			g.prog.SetValue(prog)
			switch p.Phase {
			case speedtest.PhasePing:
				g.status.SetText(fmt.Sprintf("Ping: %.1f ms (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					g.pingVal.SetText(fmt.Sprintf("%.1f ms", p.Speed))
				}
			case speedtest.PhaseServers:
				g.status.SetText("Testing game servers…")
			case speedtest.PhaseBufferbloat:
				g.status.SetText(fmt.Sprintf("Bufferbloat: %.0f%%", p.Percent))
			}
		})
	}

	<-done

	g.mu.Lock()
	g.running = false
	g.mu.Unlock()

	if runErr != nil {
		fyne.Do(func() {
			g.status.SetText("Error: " + runErr.Error())
			g.prog.SetValue(0)
			g.runBtn.Enable()
		})
		return
	}

	var serverLines []string
	for _, s := range result.Servers {
		mark := "✓"
		if !s.OK {
			mark = "✗"
		}
		serverLines = append(serverLines, fmt.Sprintf("%-18s  %4.0f ms  %s", s.Name, s.Latency, mark))
	}

	var suitLines []string
	for _, s := range result.Suitability {
		mark := "✓"
		if !s.OK {
			mark = "✗"
		}
		suitLines = append(suitLines, mark+"  "+s.Label)
	}

	isp := ""
	if result.ISP != "" {
		isp = fmt.Sprintf("%s  ·  %s, %s", result.ISP, result.City, result.Country)
	}

	fyne.Do(func() {
		g.prog.SetValue(1)
		g.status.SetText("Complete!")
		g.isp.SetText(isp)
		g.pingVal.SetText(fmt.Sprintf("%.2f ms", result.Ping))
		g.jitterVal.SetText(fmt.Sprintf("%.2f ms", result.Jitter))
		g.lossVal.SetText(fmt.Sprintf("%.1f%%", result.PacketLoss))
		g.bbVal.SetText(fmt.Sprintf("+%.0f ms", result.Bufferbloat))
		g.gradeVal.SetText(fmt.Sprintf("%s  —  %s", result.Grade, speedtest.GradeLabel(result.Grade)))
		g.serversLbl.SetText(strings.Join(serverLines, "\n"))
		g.causesLbl.SetText(strings.Join(result.Causes, "\n"))
		g.suitLbl.SetText(strings.Join(suitLines, "\n"))
		g.runBtn.Enable()
	})
}

// ── Streaming Test ────────────────────────────────────────────────────────────

type streamState struct {
	mu      sync.Mutex
	running bool

	runBtn       *widget.Button
	prog         *widget.ProgressBar
	status       *widget.Label
	isp          *widget.Label
	dlVal        *widget.Label
	ulVal        *widget.Label
	platformsLbl *widget.Label
}

func buildStreamTab() fyne.CanvasObject {
	s := &streamState{}
	s.prog = widget.NewProgressBar()
	s.status = widget.NewLabel("Press Run to start the streaming test")
	s.isp = widget.NewLabel("")
	s.dlVal = boldLabel("—")
	s.ulVal = boldLabel("—")
	s.platformsLbl = monoLabel("")

	s.runBtn = widget.NewButton("▶  Run Streaming Test", func() { go s.run() })
	s.runBtn.Importance = widget.HighImportance

	form := widget.NewForm(
		widget.NewFormItem("Download", s.dlVal),
		widget.NewFormItem("Upload", s.ulVal),
	)

	return container.NewScroll(container.NewVBox(
		s.runBtn,
		s.prog,
		s.status,
		widget.NewSeparator(),
		s.isp,
		widget.NewSeparator(),
		form,
		widget.NewSeparator(),
		widget.NewLabel("Platform Quality Assessment"),
		s.platformsLbl,
	))
}

func (s *streamState) run() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()

	fyne.Do(func() {
		s.runBtn.Disable()
		s.prog.SetValue(0)
		s.status.SetText("Starting…")
		s.platformsLbl.SetText("")
	})

	t := speedtest.NewStreaming()
	var result speedtest.StreamingResult
	var runErr error
	done := make(chan struct{})
	go func() { result, runErr = t.Run(context.Background()); close(done) }()

	phaseBase := map[string]float64{
		speedtest.PhaseDownload:  0,
		speedtest.PhaseUpload:    0.50,
		speedtest.PhasePlatforms: 0.75,
	}
	phaseEnd := map[string]float64{
		speedtest.PhaseDownload:  0.50,
		speedtest.PhaseUpload:    0.75,
		speedtest.PhasePlatforms: 1.00,
	}

	for p := range t.Progress {
		p := p
		if p.Phase == speedtest.PhaseMeta {
			fyne.Do(func() { s.status.SetText("Fetching connection info…") })
			continue
		}
		base := phaseBase[p.Phase]
		end := phaseEnd[p.Phase]
		prog := base + (end-base)*(p.Percent/100)

		fyne.Do(func() {
			s.prog.SetValue(prog)
			switch p.Phase {
			case speedtest.PhaseDownload:
				s.status.SetText(fmt.Sprintf("Download: %.1f Mbps (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					s.dlVal.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
			case speedtest.PhaseUpload:
				s.status.SetText(fmt.Sprintf("Upload: %.1f Mbps (%.0f%%)", p.Speed, p.Percent))
				if p.Speed > 0 {
					s.ulVal.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
			case speedtest.PhasePlatforms:
				s.status.SetText("Checking streaming platforms…")
			}
		})
	}

	<-done

	s.mu.Lock()
	s.running = false
	s.mu.Unlock()

	if runErr != nil {
		fyne.Do(func() {
			s.status.SetText("Error: " + runErr.Error())
			s.prog.SetValue(0)
			s.runBtn.Enable()
		})
		return
	}

	var lines []string
	for _, p := range result.Platforms {
		mark := "✓"
		if strings.Contains(p.Quality, "insufficient") {
			mark = "✗"
		}
		latStr := fmt.Sprintf("%4.0fms", p.Latency)
		if !p.OK || p.Latency == 0 {
			latStr = " n/a "
		}
		lines = append(lines, fmt.Sprintf("%-14s  %-22s  %s  %s", p.Name, p.Quality, latStr, mark))
	}

	isp := ""
	if result.ISP != "" {
		isp = fmt.Sprintf("%s  ·  %s, %s", result.ISP, result.City, result.Country)
	}

	fyne.Do(func() {
		s.prog.SetValue(1)
		s.status.SetText("Complete!")
		s.isp.SetText(isp)
		s.dlVal.SetText(fmt.Sprintf("%.2f Mbps", result.Download))
		s.ulVal.SetText(fmt.Sprintf("%.2f Mbps", result.Upload))
		s.platformsLbl.SetText(strings.Join(lines, "\n"))
		s.runBtn.Enable()
	})
}
