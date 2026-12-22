package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"time"

	"github.com/egoist/mygo"
)

const (
	trayIcon = iota
	trayLatency
	trayPulse
	trayBoth
	traySpeed
	trayRoute
	trayBudget
)

func (s snapshot) outlet() (int, string, check) {
	if s.Net.Default != "" {
		switch s.Net.Default {
		case s.Net.WiFi.Device:
			return 0, "Wi-Fi", s.WiFi
		case s.Net.USB.Device:
			return 1, "USB", s.USB
		}
	}
	return -1, "—", check{}
}

func trayText(s snapshot, r rates) string {
	i, route, c := s.outlet()
	mark := " "
	if i == 1 {
		mark = "B"
	}
	if !s.Config.Monitor {
		mark = "‖"
	} else if c.State == down || c.State == absent {
		mark = "!"
	}
	if s.Config.Monitor && s.BackupSince > 0 && i == 1 {
		return mark + " " + s.Route + " " + durationLabel(time.Now().Unix()-s.BackupSince)
	}
	if s.Config.TrayMode == trayIcon && s.Config.Monitor && (s.Verify.WebFailed || s.Verify.Tunnel.Degraded || c.State == unknown || c.State == down) {
		return "!"
	}
	switch s.Config.TrayMode {
	case trayPulse:
		return mark
	case trayBudget:
		return mark + s.UsageTitle
	case trayRoute:
		return fmt.Sprintf("%s%5s", mark, route)
	case traySpeed:
		v := r.WiFi
		if i == 1 {
			v = r.USB
		}
		if !r.OK || i < 0 {
			return mark + "↓   —  ↑   — M"
		}
		return fmt.Sprintf("%s↓%s ↑%sM", mark, trayRate(v.Down), trayRate(v.Up))
	case trayLatency, trayBoth:
		if !s.Config.Monitor || c.latency() == 0 {
			return mark + "   —ms"
		}
		return fmt.Sprintf("%s%4dms", mark, min(9999, c.latency()))
	}
	return ""
}

func trayRate(mbps float64) string {
	v := mbps / 8
	if v >= 999.95 {
		return fmt.Sprintf("%5.0f", v)
	}
	return fmt.Sprintf("%5.1f", v)
}

func pulsePNG(samples [16]int) []byte {
	img := image.NewAlpha(image.Rect(0, 0, 96, 36))
	for i, ms := range samples {
		h := 3
		if ms < 0 {
			h = 32
		} else if ms > 0 {
			h = 5 + int(24*math.Sqrt(float64(min(500, ms))/500))
		}
		draw.Draw(img, image.Rect(i*6+1, 34-h, i*6+5, 34), image.Opaque, image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// Only speed mode needs a timer. Trends reuse scheduled samples, including gaps.
func (e *engine) watchTray(ctx context.Context, tray *mygo.Tray, updates *Updates) {
	m := meter{read: readCounters}
	var tick <-chan time.Time
	var last [16]int
	var graph bool
	var r rates
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			tick = nil
		case <-e.refresh:
			s := e.state()
			updates.networkChanged(s)
			tray.SetToolTip("LinkWatch " + versionLabel() + " · " + s.Route + " · " + s.Message)
			changed.Broadcast("state")
		}
		s := e.state()
		mode := s.Config.TrayMode
		if mode == traySpeed {
			if tick == nil {
				r = m.rates(s.Net)
				tick = time.After(time.Second)
			}
		} else {
			tick = nil
		}
		if mode == trayBoth || mode == trayPulse {
			var samples [16]int
			if i, _, _ := s.outlet(); i >= 0 && s.Config.Monitor {
				samples = s.Pulse[i]
			}
			if !graph || samples != last {
				if tray.SetIconSize(pulsePNG(samples), true, 48, 18) == nil {
					graph, last = true, samples
				}
			}
		} else if graph {
			if tray.SetIcon(icon, true) == nil {
				graph = false
			}
		}
		title := trayText(s, r)
		if s.Preview {
			title = "ᴘ " + title
		}
		tray.SetTitle(title)
	}
}
