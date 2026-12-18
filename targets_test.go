package main

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestValidateTargets(t *testing.T) {
	p := defaults()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	for _, target := range []Target{
		{Protocol: "HTTPS", Address: "example.org/health", Mode: "vote"},
		{Protocol: "HTTP", Address: "example.org/status", Mode: "diag"},
		{Protocol: "DNS", Address: "example.org", Server: "114.114.114.114", Mode: "vote"},
		{Protocol: "ICMP", Address: "gateway", Mode: "diag"},
	} {
		if err := target.validate(); err != nil {
			t.Fatal(target, err)
		}
	}
	for _, target := range []Target{
		{Protocol: "ICMP", Address: "gateway", Mode: "vote"},
		{Protocol: "DNS", Address: "example.org", Server: "not-an-ip", Mode: "vote"},
		{Protocol: "HTTPS", Address: "user:pwd@example.org", Mode: "vote"},
		{Protocol: "HTTP", Address: "example.org/health?key=x", Mode: "diag"},
		{Protocol: "HTTP", Address: "example.org:8080", Mode: "diag"},
		{Protocol: "HTTPS", Address: "127.0.0.1", Mode: "vote"},
		{Protocol: "ICMP", Address: "192.168.1.1", Mode: "vote"},
		{Protocol: "DNS", Address: "a..example.org", Mode: "vote"},
		{Protocol: "FTP", Address: "example.org", Mode: "vote"},
	} {
		if target.validate() == nil {
			t.Fatal(target)
		}
	}
	for _, change := range []func(*Rules){
		func(p *Rules) { p.Targets = nil },
		func(p *Rules) { p.Targets = append(p.Targets, Target{"HTTPS", "WWW.QQ.COM/", "", "vote"}) },
		func(p *Rules) { p.Targets[6].Mode = "vote"; p.MaxPass = 3; p.BackupVotes = 4; p.RecoveryVotes = 4 },
		func(p *Rules) { p.Timeout = 0 }, func(p *Rules) { p.MaxPass = 2 }, func(p *Rules) { p.FailWindow = 1 }, func(p *Rules) { p.RecoveryWindow = 12 }, func(p *Rules) { p.BackupRounds = 0 },
	} {
		p := defaults()
		change(&p)
		if p.validate() == nil {
			t.Fatal(p)
		}
	}
}

func TestTargetModes(t *testing.T) {
	l := link{IP: "10.0.0.1"}
	p := defaults()
	fake := func(ctx context.Context, _ link, tgt Target) result {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("no deadline")
		}
		if tgt.Mode == "off" {
			t.Error("disabled target ran")
		}
		if tgt.Mode == "diag" {
			return result{Aux: true, Problem: "diagnostic only", Unsafe: true}
		}
		return result{Site: tgt.Address, Protocol: tgt.Protocol, MS: 20}
	}
	c := measureTargets(l, 1, false, false, p, fake)
	if len(c.Results) != 1 || c.Results[0].Site != "www.qq.com" {
		t.Fatal(c)
	}
	p.Targets[3].Mode = "vote"
	p.Targets[4].Mode = "off"
	c = measureTargets(l, 0, false, false, p, fake)
	if len(c.Results) != 4 || c.Results[3].Protocol != "DNS" || !p.passes(c, 4) {
		t.Fatal(c)
	}
	c = measureTargets(l, 0, false, true, p, fake)
	if len(c.Results) != 9 || c.State != good || !p.passes(c, 4) || c.latency() != 20 {
		t.Fatal(c)
	}
	p.MaxPass = 1
	c = measureTargets(l, 0, false, false, p, func(ctx context.Context, l link, tgt Target) result {
		if tgt.Mode == "vote" && tgt.Protocol != "DNS" {
			return result{Problem: "timeout"}
		}
		return fake(ctx, l, tgt)
	})
	if c.State != down || len(c.Results) != 9 || p.passes(c, 2) {
		t.Fatal(c)
	}
}

func TestRollingVotesAndBackup(t *testing.T) {
	p := defaults()
	p.Targets[3].Mode = "vote"
	p.MaxPass = 1
	p.Failures = 3
	p.FailWindow = 5
	p.BackupRounds = 2
	p.RecoveryVotes = 3
	p.RecoveryWindow = 3
	seq := []Trial{{1, 4, false}, {4, 4, false}, {0, 4, false}, {2, 4, false}, {1, 4, false}, {0, 1, false}, {0, 4, false}, {0, 4, false}, {3, 4, false}, {2, 4, false}, {3, 4, false}}
	frames, err := (&Desk{}).Simulate(p, seq)
	if err != nil {
		t.Fatal(err)
	}
	e, n, _, _ := scenario(t)
	e.cfg.Rules = p
	for i, f := range frames {
		if f.Owned != (i >= 7 && i < 10) {
			t.Fatalf("round %d: %+v", i, f)
		}
		e.measure = func(l link, _ int, full, manual bool, actual Rules) check {
			if !reflect.DeepEqual(p, actual) {
				t.Fatal("wrong policy")
			}
			if l.Device == n.USB.Device {
				if i < 4 {
					t.Fatal("early verification")
				}
				return actual.mockCheck(seq[i].USB)
			}
			return actual.mockCheck(seq[i].WiFi)
		}
		e.cycle(false)
		if !reflect.DeepEqual(e.state().Last, f.Decision) {
			t.Fatal(i, e.state().Last, f)
		}
	}
	if frames[4].Decision.Counts.Verified != 1 || frames[5].Decision.Counts.Verified != 0 {
		t.Fatal(frames)
	}
	p.Failures = 2
	p.FailWindow = 3
	p.BackupRounds = 1
	for _, series := range [][]int{{0, 4, 4, 0}, {0, -1, 0}, {0, -2, 0}} {
		var trials []Trial
		for _, v := range series {
			trials = append(trials, Trial{WiFi: v, USB: 4})
		}
		res, err := (&Desk{}).Simulate(p, trials)
		if err != nil || res[len(res)-1].Owned {
			t.Fatal(res, err)
		}
	}
}
func TestCustomRoundTrip(t *testing.T) {
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := defaults()
	p.Targets = []Target{{"DNS", "example.org", "", "vote"}, {"HTTP", "example.org/status", "", "vote"}, {"ICMP", "gateway", "", "diag"}}
	p.RecoveryWindow = 4
	p.Timeout = 5
	p.Full = true
	if err := e.configure("monitor", 0); err != nil {
		t.Fatal(err)
	}
	if err := e.saveRules(p, defaults(), false); err != nil {
		t.Fatal(err)
	}
	restored, err := newEngine(e.history.dir)
	if err != nil || !reflect.DeepEqual(restored.cfg.Rules, p) {
		t.Fatal(err, restored.cfg)
	}
}
func TestInvalidTargetsPauseMonitoring(t *testing.T) {
	dir := t.TempDir()
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := e.cfg
	cfg.Auto = true
	cfg.Targets = nil
	if err := saveJSON(e.configPath(), cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.cfg.Auto || loaded.cfg.Monitor || loaded.state().Warning == "" {
		t.Fatal(loaded.state())
	}
}
func TestUnsafeLinkBinding(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, tgt := range defaultTargets() {
		r := request(ctx, link{IP: "10.0.0.5", Device: "linkwatch-missing", DNS: "114.114.114.114"}, tgt)
		if !r.Unsafe || r.Problem == "" {
			t.Fatal(r)
		}
	}
}
