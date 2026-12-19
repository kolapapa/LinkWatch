package main

import (
	"testing"
	"time"
)

func weeklySamples(now time.Time) []record {
	var out []record
	for hour := 0; hour < 24; hour++ {
		for minute := 0; minute < 12; minute++ {
			at := time.Date(now.Year(), now.Month(), now.Day()-2, hour, minute, 0, 0, now.Location())
			w := check{State: good, Results: []result{{Site: "example.org", Protocol: "HTTPS", MS: 42}}}
			b := w
			if minute < map[int]int{8: 2, 12: 1, 17: 5, 18: 3, 21: 1}[hour] {
				w.State = down
				w.Results = []result{{Site: "example.org", Protocol: "HTTPS", Problem: "超时"}}
			}
			out = append(out, record{At: at.Unix(), Kind: "巡检", WiFi: w, USB: b, Interval: 60, Trace: &roundTrace{Before: "Wi-Fi", After: "Wi-Fi"}})
		}
	}
	return out
}
func TestWeeklyReport(t *testing.T) {
	now := time.Date(2026, 5, 12, 14, 0, 0, 0, time.Local)
	rows := weeklySamples(now)
	rows = append(rows, record{Kind: "手动", WiFi: check{State: down}}, record{Kind: "巡检", At: now.Unix() - 100, WiFi: check{State: unknown}}, record{Kind: "巡检", At: now.Unix() - 50, WiFi: check{State: absent}, Action: "切换保护"})
	report := analyze(rows, now.Unix())
	w := summarizeWeek(rows, report.Events, []takeoverUsage{{Start: now.Add(-week - time.Second).Unix(), Bytes: 55}, {Start: now.Unix() - 100, Bytes: 20}}, now)
	if w.Peak != 17 || w.WiFi.Valid != 289 || w.WiFi.Good != 276 || w.PairedBackup.Good != 288 || w.PairedWiFi.Valid != 288 || w.Unknown != 1 || w.Absent != 1 || w.Recovered != 5 || w.Blocked != 1 || w.Bytes != 20 || w.SessionCount != 1 {
		t.Fatal(w)
	}
}
func TestWeeklySparseAndMismatched(t *testing.T) {
	now := time.Now()
	rows := exampleRounds(now.Unix())
	rows[3].USB = check{State: good, Results: []result{{Site: "other.example"}}}
	rows[4].USB = rows[4].WiFi
	w := summarizeWeek(rows, analyze(rows, now.Unix()).Events, nil, now)
	if w.Peak != -1 || w.PairedWiFi.Valid != 1 || w.Recovered != 1 || w.Takes != 1 || w.SessionCount != 0 {
		t.Fatal(w)
	}
	if comparableChecks(check{State: good}, check{State: good}) {
		t.Fatal("empty targets")
	}
	if w := summarizeWeek(nil, nil, nil, now); w.Peak != -1 || w.WiFi.Valid != 0 {
		t.Fatal(w)
	}
}
