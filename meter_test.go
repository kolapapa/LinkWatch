package main

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestReadCounters(t *testing.T) {
	got, err := readCounters()
	if err != nil {
		t.Fatal(err)
	}
	if lo, ok := got["lo0"]; !ok || lo.In == 0 && lo.Out == 0 {
		t.Fatal("no loopback counters", got)
	}
}

func TestMeter(t *testing.T) {
	next := map[string]counters{"en0": {1000, 500}, "en8": {0, 0}}
	var fail error
	m := meter{read: func() (map[string]counters, error) { return next, fail }}
	if _, ok := m.sample("en0", "en8"); ok {
		t.Fatal("first sample has no baseline")
	}
	m.at = m.at.Add(-time.Second)
	next = map[string]counters{"en0": {1000 + 1_250_000, 500 + 125_000}, "en8": {0, 0}}
	s, ok := m.sample("en0", "en8", "")
	if !ok || math.Abs(s[0].Down-10) > 0.3 || math.Abs(s[0].Up-1) > 0.05 || s[1] != (speed{}) || s[2] != (speed{}) {
		t.Fatal(s, ok)
	}
	// A counter reset or a missing interface gives zero, not a huge number.
	m.at = m.at.Add(-time.Second)
	next = map[string]counters{"en0": {10, 10}}
	if s, ok = m.sample("en0", "en8"); !ok || s[0] != (speed{}) || s[1] != (speed{}) {
		t.Fatal(s)
	}
	m.at = m.at.Add(-time.Minute)
	if _, ok = m.sample("en0"); ok {
		t.Fatal("stale average reported")
	}
	m.at = m.at.Add(-time.Second)
	fail = errors.New("sysctl")
	if _, ok = m.sample("en0"); ok {
		t.Fatal("error reported as a sample")
	}
}

func TestGuessKind(t *testing.T) {
	for name, want := range map[string]string{
		"U30 Pro OpenWrt ncm + serial": "f50pro",
		"ZTE F50":                      "f50",
		"U60 Pro":                      "u60pro",
		"V50 5G":                       "v50",
		"iPhone USB":                   "phone",
		"USB 10/100/1000 LAN":          "dongle",
		"Thunderbolt Ethernet Slot 1":  "dongle",
		"Huawei 5G CPE":                "cpe",
		"Something":                    "f50pro",
	} {
		if got := guessKind(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestIcon(t *testing.T) {
	e, _, _, _ := scenario(t)
	e.view.Net.USB.Name = "stick"
	if e.setIcon("stick", "toaster") == nil || e.setIcon("", "phone") == nil {
		t.Fatal("bad icon accepted")
	}
	shared := e.state().Config.Icons
	if err := e.setIcon("stick", "phone"); err != nil || e.state().Net.Kind != "phone" || shared != nil {
		t.Fatal(err, e.state().Net)
	}
	again, err := newEngine(e.history.dir)
	if err != nil || again.cfg.Icons["stick"] != "phone" {
		t.Fatal(err, again.cfg.Icons)
	}
	if err := e.setIcon("stick", ""); err != nil || e.cfg.Icons != nil || e.state().Net.Kind != guessKind("stick") {
		t.Fatal(err, e.cfg.Icons, e.state().Net.Kind)
	}
	if len(e.history.rows) != 0 {
		t.Fatal("icon changes are cosmetic and stay out of history")
	}
}
