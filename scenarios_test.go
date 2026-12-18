package main

import (
	"testing"
	"time"
)

// Scheduled rounds run against an in-memory routing table. No OS writes.
func scenario(t *testing.T) (*engine, *network, *string, *string) {
	t.Helper()
	n, sw := fixture(t)
	e, err := newEngine(sw.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.sw = *sw
	e.view.Net = *n
	e.cfg.Auto = true
	e.cfg.Monitor = false
	w, u := down, good
	e.measure = func(l link, _ int, full, manual bool, _ Rules) check {
		c := check{At: time.Now().Unix(), State: w}
		if l.Device == n.USB.Device {
			c.State = u
			if !full && e.sw.held == nil {
				t.Fatal("takeover without a full check")
			}
		}
		if c.State == good {
			c.Results = mockCheck(3).Results
		}
		return c
	}
	return e, n, &w, &u
}
func TestScheduledFailover(t *testing.T) {
	e, n, w, u := scenario(t)
	*u = partial
	e.cycle(false)
	e.cycle(false)
	if n.Default != "w0" {
		t.Fatal("unverified backup promoted")
	}
	*u = good
	e.cycle(false)
	if n.Default != "u0" || !e.state().Owned {
		t.Fatal(e.state())
	}
	*w = good
	e.cycle(true)
	e.cycle(false)
	if n.Default != "u0" {
		t.Fatal("manual sample counted")
	}
	*w = down
	e.cycle(false)
	*w = good
	e.cycle(false)
	e.cycle(false)
	if n.Default != "w0" || e.state().Owned {
		t.Fatal("did not restore")
	}
}
func TestSafety(t *testing.T) {
	for _, kind := range []string{"vpn", "observe", "sleep", "unplug", "pause", "exit", "manual"} {
		t.Run(kind, func(t *testing.T) {
			e, n, _, _ := scenario(t)
			if kind == "vpn" {
				n.Guard = "VPN"
			}
			if kind == "observe" {
				e.cfg.Auto = false
			}
			e.cycle(false)
			if kind == "sleep" {
				e.wake(true)
				e.wake(false)
			}
			e.cycle(false)
			if kind == "vpn" || kind == "observe" || kind == "sleep" {
				if n.Default != "w0" || e.state().Owned {
					t.Fatal("unexpected change")
				}
				return
			}
			if n.Default != "u0" {
				t.Fatal("takeover failed")
			}
			switch kind {
			case "unplug":
				n.USB = link{}
				e.cycle(false)
			case "pause":
				if err := e.configure("monitor", 0); err != nil {
					t.Fatal(err)
				}
			case "exit":
				if err := e.shutdown(); err != nil {
					t.Fatal(err)
				}
			case "manual":
				n.Order = append([]service{{"new", "LAN", "en20"}}, n.Order...)
				e.cycle(false)
				if n.Order[0].Name != "new" || e.cfg.Auto {
					t.Fatal("manual change lost")
				}
				return
			}
			if n.Default != "w0" || e.sw.held != nil {
				t.Fatal("failed to restore")
			}
		})
	}
}
func TestChangedMidProbe(t *testing.T) {
	n, s := fixture(t)
	old := *n
	n.USB.IP = "192.168.77.100"
	if s.take(old) == nil || n.Default != "w0" {
		t.Fatal("stale test promoted a different interface")
	}
}
func TestPartialHTTP(t *testing.T) {
	r := result{Problem: "HTTP 501", Code: 501}
	ok := result{Code: 200}
	if classify([]result{ok, r, ok}) != good || classify([]result{r, r, r}) != unknown {
		t.Fatal("unsupported HEAD treated as an outage")
	}
}
