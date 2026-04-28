package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"speedtest/core"
)

const autoRefreshSecs = 300 // 5 minutes

type widgetApp struct {
	mu      sync.Mutex
	running bool

	dlLbl    *widget.Label
	ulLbl    *widget.Label
	pingLbl  *widget.Label
	gradeLbl *widget.Label
	ispLbl   *widget.Label
	timeLbl  *widget.Label
	statusLbl *widget.Label
	nextLbl  *widget.Label
	runBtn   *widget.Button

	countdown int
	stopTimer chan struct{}
}

func main() {
	w := &widgetApp{stopTimer: make(chan struct{}, 1)}

	a := app.NewWithID("com.speedtest.widget")
	a.Settings().SetTheme(theme.DarkTheme())

	win := a.NewWindow("⚡ Speed Monitor")
	win.SetFixedSize(true)
	win.Resize(fyne.NewSize(330, 210))

	w.dlLbl = boldLabel("—")
	w.ulLbl = boldLabel("—")
	w.pingLbl = widget.NewLabel("—")
	w.gradeLbl = boldLabel("—")
	w.ispLbl = widget.NewLabel("Not tested yet")
	w.timeLbl = widget.NewLabel("")
	w.statusLbl = widget.NewLabel("")
	w.nextLbl = widget.NewLabel("")

	w.runBtn = widget.NewButton("Run Now", func() { go w.run() })

	speedRow := container.NewGridWithColumns(4,
		widget.NewLabel("↓"), w.dlLbl,
		widget.NewLabel("↑"), w.ulLbl,
	)
	metaRow := container.NewGridWithColumns(4,
		widget.NewLabel("Ping"), w.pingLbl,
		widget.NewLabel("Grade"), w.gradeLbl,
	)

	win.SetContent(container.NewPadded(container.NewVBox(
		speedRow,
		metaRow,
		w.ispLbl,
		widget.NewSeparator(),
		container.NewHBox(w.runBtn, w.nextLbl),
		container.NewHBox(w.statusLbl, w.timeLbl),
	)))

	go func() {
		time.Sleep(500 * time.Millisecond)
		w.run()
	}()

	win.ShowAndRun()
}

func (w *widgetApp) run() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()

	// Cancel any running countdown.
	select {
	case w.stopTimer <- struct{}{}:
	default:
	}

	fyne.Do(func() {
		w.runBtn.Disable()
		w.statusLbl.SetText("Testing…")
		w.nextLbl.SetText("")
	})

	t := speedtest.New()
	var result speedtest.Result
	var runErr error
	done := make(chan struct{})
	go func() { result, runErr = t.Run(context.Background()); close(done) }()

	for p := range t.Progress {
		p := p
		fyne.Do(func() {
			switch p.Phase {
			case speedtest.PhaseDownload:
				if p.Speed > 0 {
					w.dlLbl.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
				w.statusLbl.SetText("↓ Downloading…")
			case speedtest.PhaseUpload:
				if p.Speed > 0 {
					w.ulLbl.SetText(fmt.Sprintf("%.1f Mbps", p.Speed))
				}
				w.statusLbl.SetText("↑ Uploading…")
			case speedtest.PhasePing:
				if p.Speed > 0 {
					w.pingLbl.SetText(fmt.Sprintf("%.0f ms", p.Speed))
				}
				w.statusLbl.SetText("Measuring ping…")
			}
		})
	}

	<-done

	w.mu.Lock()
	w.running = false
	w.mu.Unlock()

	if runErr != nil {
		fyne.Do(func() {
			w.statusLbl.SetText("Error!")
			w.runBtn.Enable()
		})
		return
	}

	fyne.Do(func() {
		w.dlLbl.SetText(fmt.Sprintf("%.1f Mbps", result.Download))
		w.ulLbl.SetText(fmt.Sprintf("%.1f Mbps", result.Upload))
		w.pingLbl.SetText(fmt.Sprintf("%.0f ms", result.Ping))
		w.gradeLbl.SetText(fmt.Sprintf("%s (%s)", result.Grade, speedtest.GradeLabel(result.Grade)))
		if result.ISP != "" {
			w.ispLbl.SetText(fmt.Sprintf("%s · %s, %s", result.ISP, result.City, result.Country))
		}
		w.statusLbl.SetText("Updated")
		w.timeLbl.SetText(time.Now().Format("15:04"))
		w.runBtn.Enable()
	})

	go w.startCountdown()
}

func (w *widgetApp) startCountdown() {
	w.countdown = autoRefreshSecs
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	for {
		select {
		case <-w.stopTimer:
			fyne.Do(func() { w.nextLbl.SetText("") })
			return
		case <-tick.C:
			w.countdown--
			if w.countdown <= 0 {
				fyne.Do(func() { w.nextLbl.SetText("") })
				go w.run()
				return
			}
			mins := w.countdown / 60
			secs := w.countdown % 60
			label := fmt.Sprintf("  Next: %d:%02d", mins, secs)
			fyne.Do(func() { w.nextLbl.SetText(label) })
		}
	}
}

func boldLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.TextStyle = fyne.TextStyle{Bold: true}
	return l
}
