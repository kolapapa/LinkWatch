package main

import "time"

type weeklyCount struct{ Valid, Good int }
type weeklyReport struct {
	WiFi, PairedWiFi, PairedBackup                   weeklyCount
	Hours                                            [24]weeklyCount
	Peak, Recovered, Takes, Blocked, Unknown, Absent int
	SessionCount                                     int
	Bytes                                            int64
	Limited                                          bool
}

func (w *weeklyCount) add(state string) {
	w.Valid++
	if state == good {
		w.Good++
	}
}
func measured(c check) bool { return c.State == good || c.State == partial || c.State == down }

func comparableChecks(a, b check) bool {
	if !measured(a) || !measured(b) {
		return false
	}
	x, y := primaryResults(a.Results), primaryResults(b.Results)
	if len(x) == 0 || len(x) != len(y) {
		return false
	}
	for i, r := range x {
		if r.Site == "" || r.Site != y[i].Site || r.Protocol != y[i].Protocol {
			return false
		}
	}
	return true
}

// The caller supplies the same rolling window as the incident list.
func summarizeWeek(rows []record, events []incident, sessions []takeoverUsage, now time.Time) weeklyReport {
	w := weeklyReport{Peak: -1}
	for _, ev := range events {
		if ev.Status == "已恢复" {
			w.Recovered++
		}
	}
	for _, r := range rows {
		if r.Kind != "巡检" || r.At > now.Unix() {
			continue
		}
		if tookOver(r) {
			w.Takes++
		}
		if r.Action == "切换保护" {
			w.Blocked++
		}
		if r.WiFi.State == absent {
			w.Absent++
		} else if !measured(r.WiFi) {
			w.Unknown++
			continue
		}
		w.WiFi.add(r.WiFi.State)
		w.Hours[time.Unix(r.At, 0).Hour()].add(r.WiFi.State)
		if comparableChecks(r.WiFi, r.USB) {
			w.PairedWiFi.add(r.WiFi.State)
			w.PairedBackup.add(r.USB.State)
		}
	}
	for i, h := range w.Hours {
		if h.Valid < 10 || h.Valid-h.Good < 2 {
			continue
		}
		if w.Peak < 0 || h.Good*w.Hours[w.Peak].Valid < w.Hours[w.Peak].Good*h.Valid {
			w.Peak = i
		}
	}
	cut := now.Add(-week).Unix()
	for _, s := range sessions {
		if s.Start < cut || s.Start > now.Unix() {
			continue
		}
		w.Bytes += s.Bytes
		w.SessionCount++
	}
	w.Limited = len(sessions) == 20 && w.SessionCount == 20
	return w
}
