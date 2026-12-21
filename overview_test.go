package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestStartupRecoveryBeforeLoadingData(t *testing.T) {
	for _, failure := range []string{"settings", "history", "conflict", "unreadable"} {
		t.Run(failure, func(t *testing.T) {
			n, sw := fixture(t)
			if err := sw.take(*n); err != nil {
				t.Fatal(err)
			}
			sw.held = nil
			path := filepath.Join(sw.dir, "settings.json")
			if err := saveJSON(path, settings{Rules: defaults(), Auto: true, Monitor: true}); err != nil {
				t.Fatal(err)
			}
			const damaged = `{"Targets":[{"Address":"invalid"}],"Auto":true,"Monitor":"oops"}`
			switch failure {
			case "settings":
				if err := os.WriteFile(path, []byte(damaged), 0600); err != nil {
					t.Fatal(err)
				}
			case "history":
				a := archive{dir: sw.dir}
				if err := os.Mkdir(a.path(time.Now()), 0700); err != nil {
					t.Fatal(err)
				}
			case "conflict":
				n.Order[2].Name = "edited"
			case "unreadable":
				n.Order = nil
			}
			e, err := openEngine(*sw)
			if failure == "history" {
				if err == nil || n.Default != "w0" {
					t.Fatal(err, n.Default)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if e.cfg.Auto || e.view.Warning == "" {
				t.Fatal(e.state())
			}
			var saved settings
			if err := readJSON(path, &saved); err != nil || saved.Auto {
				t.Fatal(err, saved)
			}
			_, err = os.Stat(sw.path())
			if failure == "unreadable" {
				if err != nil || !e.state().Owned {
					t.Fatal("lost pending snapshot")
				}
				return
			}
			if !os.IsNotExist(err) || e.state().Owned {
				t.Fatal("stale snapshot")
			}
			if failure == "conflict" {
				if n.Order[2].Name != "edited" {
					t.Fatal("overwrote external order")
				}
				return
			}
			files, _ := filepath.Glob(filepath.Join(sw.dir, "settings-invalid-*.json"))
			if len(files) != 1 || e.cfg.Monitor || n.Default != "w0" {
				t.Fatal(files, e.cfg, n.Default)
			}
			raw, err := os.ReadFile(files[0])
			if err != nil || string(raw) != damaged || e.cfg.Targets[0] != defaultTargets()[0] {
				t.Fatal(err, string(raw))
			}
		})
	}
}

func TestRepeatTakeoverProtection(t *testing.T) {
	e, _, wifi, _ := scenario(t)
	var trials []Trial
	for range 4 {
		for _, hits := range []int{0, 0, 3, 3} {
			trials = append(trials, Trial{WiFi: hits, USB: 3})
		}
	}
	frames, err := (&Desk{}).Simulate(e.cfg.Rules, trials)
	if err != nil {
		t.Fatal(err)
	}
	for i, trial := range trials {
		*wifi = down
		if trial.WiFi > 0 {
			*wifi = good
		}
		e.cycle(false)
		want := i < 12 && (i%4 == 1 || i%4 == 2)
		if e.state().Owned != want || frames[i].Owned != want {
			t.Fatal(i, e.state().Last, frames[i])
		}
		if i == 13 && (!strings.Contains(e.state().Last.Reason, "频繁") || !strings.Contains(frames[i].Decision.Reason, "频繁")) {
			t.Fatal("missing cooldown reason")
		}
	}
	if e.flaps.guard(e.flaps.until, false, "") != "" || e.flaps.guard(0, true, "") != "" || e.flaps.guard(0, false, "VPN") != "VPN" {
		t.Fatal("cooldown blocked recovery, expired late or hid a guard")
	}
}

func TestReadiness(t *testing.T) {
	n, _ := fixture(t)
	n.USB.Gateway = "192.168.77.1"
	s := snapshot{Net: *n, Config: settings{Rules: defaults()}}
	want := func(v string) {
		t.Helper()
		if got, why, _ := s.readiness(); got != v {
			t.Fatal(got, why)
		}
	}
	want("待验证")
	s.USB = mockCheck(3)
	s.USB.At = time.Now().Unix()
	want("已就绪")
	s.USB.At -= 901
	want("待验证")
	s.USB.At += 901
	s.USB.Results = s.USB.Results[:1]
	want("待验证")
	s.USB = mockCheck(0)
	s.USB.At = time.Now().Unix()
	want("不可用")
	s.Net.Guard = "VPN"
	want("受保护")
	s.Net.Guard = ""
	s.Net.Order = nil
	want("受保护")
	s.Net.Default = n.USB.Device
	want("正在使用")
}

func TestThemePersistence(t *testing.T) {
	dir := t.TempDir()
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e.state().Config.Theme != themeAurora {
		t.Fatal("unexpected default theme")
	}
	for _, theme := range []int{themeSea, themeApricot, themeAurora} {
		e.streak.Failed = 1
		if err := e.configure("theme", theme); err != nil {
			t.Fatal(err)
		}
		if e.state().Config.Theme != theme || e.streak.Failed != 1 || e.timer != nil || e.state().Count != 0 || e.cfg.Auto {
			t.Fatal(e.state())
		}
		e, err = newEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		if e.cfg.Theme != theme {
			t.Fatal("theme lost after restart")
		}
	}
	if e.configure("theme", -1) == nil || e.configure("theme", themeApricot+1) == nil {
		t.Fatal("unknown theme accepted")
	}
	for _, config := range []string{`{"Interval":120}`, `{"Interval":120,"Theme":99}`} {
		if err := os.WriteFile(e.configPath(), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		e, err = newEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		if e.cfg.Theme != themeAurora || e.cfg.Interval != 120 {
			t.Fatal(e.cfg)
		}
	}
}

func TestTrayModesAndNotificationLeaveRoundsIntact(t *testing.T) {
	e, n, _, _ := scenario(t)
	e.cycle(false)
	before := e.state()
	counts := e.streak
	if err := e.configure("notify", 1); err != nil {
		t.Fatal(err)
	}
	for mode := trayIcon; mode <= trayRoute; mode++ {
		if err := e.configure("trayMode", mode); err != nil {
			t.Fatal(err)
		}
		s := e.state()
		s.Config.Monitor = true
		a := trayText(s, rates{})
		s.Net.Default = n.USB.Device
		s.USB = check{State: good, Results: []result{{MS: 27}}}
		b := trayText(s, rates{OK: true, USB: speed{Down: 80, Up: 8}})
		if mode == trayIcon && (a != "!" || b != "") || mode != trayIcon && (!strings.HasPrefix(b, "B") || utf8.RuneCountInString(a) != utf8.RuneCountInString(b)) {
			t.Fatal(mode, a, b)
		}
	}
	if e.streak != counts || e.state().LastAt != before.LastAt || e.state().Next != before.Next || e.configure("trayMode", 99) == nil {
		t.Fatal("preferences affected scheduling")
	}
	e2, err := newEngine(e.history.dir)
	if err != nil || !e2.cfg.Notify || e2.cfg.TrayMode != trayRoute {
		t.Fatal(err)
	}
	if e.state().Pulse[0][15] != -1 {
		t.Fatal("missing outage")
	}
	img, err := png.Decode(bytes.NewReader(pulsePNG(e.state().Pulse[0])))
	if err != nil || img.Bounds().Dx() != 96 || img.Bounds().Dy() != 36 {
		t.Fatal(err)
	}
}
