package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

const testEndpoint = "203.0.113.7:8443"

func TestTCPValidation(t *testing.T) {
	for _, target := range []string{"localhost:443", "127.0.0.1:443", "192.168.1.1:80", "100.64.1.1:443", "[::1]:8080", "1.1.1.1:0", "1.1.1.1:65536", "1.1.1.1"} {
		if validateEndpoint(target) == nil {
			t.Fatal(target)
		}
	}
	if validateEndpoint("") != nil || validateEndpoint(testEndpoint) != nil {
		t.Fatal("unexpected rejection")
	}
	if probeTCP(link{Device: "missing", IP: "192.0.2.4"}, testEndpoint, time.Second) != unknown {
		t.Fatal("binding failure counted as outage")
	}
}

func TestCriticalBacktest(t *testing.T) {
	p := defaults()
	p.CriticalTCP = testEndpoint
	rows := historicalRounds(1000)
	if r := backtest("", p, rows); r.Missing == 0 || r.Takes != 0 {
		t.Fatal(r)
	}
	for i := range rows {
		rows[i].WiFi.TCPTarget = testEndpoint
		rows[i].WiFi.TCPState = good
	}
	if r := backtest("", p, rows); r.Takes != 1 || r.Restores != 1 {
		t.Fatal(r)
	}
}

func TestLiveCritical(t *testing.T) {
	target := os.Getenv("LINKWATCH_TCP")
	if os.Getenv("LINKWATCH_LIVE") != "1" || target == "" {
		t.Skip()
	}
	if err := validateEndpoint(target); err != nil {
		t.Fatal(err)
	}
	n := inspect(settings{})
	for _, l := range []link{n.WiFi, n.USB} {
		if l.IP != "" {
			t.Log(l.Device, probeTCP(l, target, 3*time.Second))
		}
	}
}

func TestCriticalRecovery(t *testing.T) {
	e, n, w, u := scenario(t)
	e.cfg.CriticalTCP = testEndpoint
	wifi, usb := down, good
	calls := 0
	e.tcp = func(l link, target string, timeout time.Duration) string {
		calls++
		if target != testEndpoint || timeout != 3*time.Second {
			t.Fatal(target, timeout)
		}
		if l.Device == n.WiFi.Device {
			return wifi
		}
		return usb
	}
	*w = good
	e.cycle(false)
	e.cycle(true)
	if e.state().Owned {
		t.Fatal("manual sample promoted backup")
	}
	e.cycle(false)
	if !e.state().Owned {
		t.Fatal("healthy websites masked the failed service")
	}
	e.cycle(false)
	e.cycle(false)
	if !e.state().Owned {
		t.Fatal("restored with service unreachable on Wi-Fi")
	}
	wifi = good
	e.cycle(false)
	if !e.state().Owned {
		t.Fatal("early restore")
	}
	e.cycle(false)
	if e.state().Owned {
		t.Fatal("did not restore")
	}
	wifi, usb = down, down
	e.cycle(false)
	e.cycle(false)
	if e.state().Owned {
		t.Fatal("shared outage triggered takeover")
	}
	usb = good
	*u = partial
	e.cycle(false)
	e.cycle(false)
	if e.state().Owned {
		t.Fatal("unverified backup promoted")
	}
	if e.state().Last.Delay != e.cfg.Retry || !strings.Contains(e.state().Last.Reason, "备用常规检测未达标") {
		t.Fatal(e.state().Last)
	}
	e.cfg.CriticalTCP = ""
	before := calls
	e.cycle(false)
	if before != calls {
		t.Fatal("disabled probe ran")
	}
}
