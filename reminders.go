package main

import (
	"fmt"
	"time"
)

func reminderMinute(minutes int64) int64 {
	switch {
	case minutes >= 60:
		return minutes / 60 * 60
	case minutes >= 30:
		return 30
	case minutes >= 15:
		return 15
	case minutes >= 5:
		return 5
	}
	return 0
}

func durationLabel(seconds int64) string {
	minutes := max(0, seconds/60)
	if minutes == 0 {
		return "<1m"
	}
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	return fmt.Sprintf("%dh%02dm", minutes/60, minutes%60)
}

func (e *engine) takeoverSummary(now int64) string {
	text := durationLabel(now - e.since)
	if sessions := e.usage.Sessions; len(sessions) > 0 && sessions[0].Start >= e.since-1 {
		text += fmt.Sprintf(" · %.1f MB", float64(sessions[0].Bytes)/1e6)
	}
	return text
}

func (e *engine) remind(s snapshot, now time.Time) {
	if e.since == 0 || !s.Owned || s.Net.Default != s.Net.USB.Device {
		return
	}
	minute := reminderMinute((now.Unix() - e.since) / 60)
	if minute <= e.reminded {
		return
	}
	e.reminded = minute
	if e.cfg.Notify && e.notify != nil && now.Unix() >= e.mutedUntil {
		reason := s.Last.Reason
		if s.WiFi.Diagnostics != "" {
			reason = "Wi-Fi 解析异常，正在复查"
		}
		go e.notify("仍在使用 " + s.Route + " · " + e.takeoverSummary(now.Unix()) + " · " + reason)
	}
}

func (d *Desk) MuteReminder() {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.since == 0 {
		return
	}
	e.mutedUntil = time.Now().Add(time.Hour).Unix()
	e.publish(e.state())
}
