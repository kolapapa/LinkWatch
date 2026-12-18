package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPreviewMatchesScheduledRounds(t *testing.T) {
	e, n, _, _ := scenario(t)
	p := defaults()
	p.Interval, p.Retry, p.Failures, p.BackupVotes, p.RecoveryInterval, p.Recoveries, p.RecoveryVotes = 120, 15, 3, 3, 60, 3, 3
	e.cfg.Rules = p
	inputs := []Trial{
		{WiFi: 3, USB: 3}, {USB: 3}, {USB: 3}, {USB: 2}, {USB: 3},
		{WiFi: 3, USB: 3}, {WiFi: 2, USB: 3}, {WiFi: 3, USB: 3}, {WiFi: 3, USB: 3}, {WiFi: 3, USB: 3},
	}
	frames, err := (&Desk{e}).Simulate(p, inputs)
	if err != nil || len(frames) != len(inputs) || e.sw.held != nil || len(e.history.rows) != 0 || e.streak != (streak{}) {
		t.Fatal(err, frames)
	}
	times := []int{0, 120, 135, 150, 165, 225, 285, 345, 405, 465}
	for i, f := range frames {
		if f.At != times[i] || f.Owned != (i >= 4 && i < 9) {
			t.Fatal(i, f)
		}
		e.measure = func(l link, _ int, full, manual bool, _ Rules) check {
			if l.Device == n.USB.Device {
				if i < 3 || (!full && e.sw.held == nil) {
					t.Fatal("premature or incomplete USB check", i)
				}
				return mockCheck(inputs[i].USB)
			}
			if e.sw.held != nil && !full {
				t.Fatal("incomplete Wi-Fi recovery check")
			}
			return mockCheck(inputs[i].WiFi)
		}
		e.cycle(false)
		v := e.state()
		if !reflect.DeepEqual(v.Last, f.Decision) || v.Owned != f.Owned || v.Next-v.LastAt != int64(f.Decision.Delay) {
			t.Fatal(i, v.Last, f)
		}
	}
}

func TestIncompleteVotesCannotSwitch(t *testing.T) {
	p := defaults()
	for _, c := range []check{{}, {State: good}, {State: good, Results: []result{{}, {}}}, {State: good, Results: []result{{}, {}, {Unsafe: true}}}, mockCheck(-1), mockCheck(1)} {
		if p.decide(streak{Failed: 1}, false, mockCheck(0), c, "", true).Move != "" || p.decide(streak{Recovered: 1}, true, c, mockCheck(3), "", true).Move != "" {
			t.Fatal(c)
		}
	}
}

func TestGuardedPreview(t *testing.T) {
	d := &Desk{}
	for _, inputs := range [][]Trial{nil, make([]Trial, 33), {{USB: 4}}, {{WiFi: -3}}} {
		if _, err := d.Simulate(defaults(), inputs); err == nil {
			t.Fatal(inputs)
		}
	}
	frames, err := d.Simulate(defaults(), []Trial{{USB: 3, VPN: true}, {USB: 3, VPN: true}, {USB: 3}, {USB: 3}, {USB: -2}})
	if err != nil || frames[1].Owned || frames[2].Owned || !frames[3].Owned || frames[4].Owned || frames[4].Decision.Move != "restore" {
		t.Fatal(err, frames)
	}
}

func TestLegacySettingsAndSafeSave(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"Interval":120,"Monitor":false,"Standby":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := defaults()
	old.Interval = 120
	if !reflect.DeepEqual(e.cfg.Rules, old) {
		t.Fatal(e.cfg)
	}
	next := old
	next.Failures = 4
	next.RecoveryVotes = 3
	e.streak.Failed = 1
	e.sw.held = &lease{}
	if e.saveRules(next, old, false) == nil {
		t.Fatal("saved during takeover")
	}
	e.sw.held = nil
	if e.saveRules(next, defaults(), false) == nil || e.streak.Failed != 1 {
		t.Fatal("stale edit")
	}
	e.cfg.Auto = true
	if e.saveRules(next, old, false) == nil {
		t.Fatal("applied without confirmation")
	}
	e.cfg.Auto = false
	if err := e.saveRules(next, old, false); err != nil || e.streak.Failed != 0 || len(e.history.rows) != 1 || e.timer != nil {
		t.Fatal(err, e.state())
	}
	restarted, err := newEngine(dir)
	if err != nil || !reflect.DeepEqual(restarted.cfg, settings{Standby: true, AutoUpdate: true, AllowLocalProxy: true, Rules: next}) {
		t.Fatal(err, restarted.cfg)
	}
}
