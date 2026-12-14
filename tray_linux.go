package main

import (
	"bytes"
	"fmt"
	"fyne.io/systray"
	"image"
	inkcolor "image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
)

func statusTitle(r response) string {
	if r.Problem != "" {
		return "MicMute · Вход недоступен"
	}
	title := "Микрофон включён"
	if r.Muted {
		title = "Микрофон выключен"
	} else if r.Holding {
		title = "Можно говорить"
	}
	return fmt.Sprintf("%s · %s", title, plain(r.Name))
}

// A transparent 48px template leaves enough pixels for high-DPI panels.
// The slash and the warning have distinct outlines even on monochrome themes.
func micIcon(muted, failed bool) []byte {
	im := image.NewRGBA(image.Rect(0, 0, 48, 48))
	ink := inkcolor.RGBA{127, 230, 204, 255}
	if muted {
		ink = inkcolor.RGBA{255, 146, 137, 255}
	}
	if failed {
		ink = inkcolor.RGBA{255, 208, 112, 255}
	}
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			u, v := float64(x)-23.5, float64(y)+0.5
			r := math.Hypot(u, v-21)
			on := math.Hypot(u, math.Max(0, math.Abs(v-16)-6)) < 8 ||
				v >= 21 && r >= 12 && r < 16 || v >= 18 && v < 21 && math.Abs(u) >= 12 && math.Abs(u) < 16 ||
				v >= 36 && v <= 44 && math.Abs(u) < 2 || v >= 41 && v <= 45 && math.Abs(u) < 9
			if muted {
				d := math.Abs(v - u - 23)
				if d < 6 {
					on = d < 3 && x >= 4 && x < 44
				}
			}
			if failed {
				on = math.Abs(u) < 3 && v > 9 && v < 28 || math.Hypot(u, v-34) < 3 || math.Abs(math.Hypot(u, v-24)-21) < 2
			}
			if on {
				im.SetRGBA(x, y, ink)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	return b.Bytes()
}

func startTray(s *service) func(response) {
	updates := make(chan response, 1)
	registered := make(chan struct{})
	systray.SetOnTapped(func() { s.submit(message{Action: "toggle"}) })
	start, _ := systray.RunWithExternalLoop(func() {
		systray.SetTitle("MicMute")
		systray.SetIcon(micIcon(false, true))
		status := systray.AddMenuItem("MicMute", "")
		status.Disable()
		toggle := systray.AddMenuItem("Переключить микрофон", "")
		settings := systray.AddMenuItem("Открыть MicMute…", "")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Завершить MicMute", "")
		go func() {
			<-registered
			for {
				select {
				case r := <-updates:
					status.SetTitle(statusTitle(r))
					systray.SetTooltip(statusTitle(r))
					systray.SetIcon(micIcon(r.Muted, r.Problem != ""))
					if r.Problem != "" {
						toggle.Disable()
					} else {
						toggle.Enable()
					}
					if r.Muted {
						toggle.SetTitle("Включить микрофон")
					} else {
						toggle.SetTitle("Выключить микрофон")
					}
				case <-toggle.ClickedCh:
					s.submit(message{Action: "toggle"})
				case <-settings.ClickedCh:
					if path, err := os.Executable(); err == nil {
						go exec.Command(path, "gui").Run()
					}
				case <-quit.ClickedCh:
					s.submit(message{Action: "quit"})
					return
				}
			}
		}()
	}, nil)
	go func() { start(); close(registered) }()
	// Never delay a release while waiting for the panel's session bus.
	return func(r response) {
		select {
		case <-updates:
		default:
		}
		updates <- r
	}
}
