package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func seedUsage(e *engine) {
	e.op.Lock()
	defer e.op.Unlock()
	now := time.Now()
	for i, mb := range []int64{2512, 980, 1240, 310, 1560, 730, 1940, 1180, 420, 730, 1400, 300, 1240, 820} {
		e.usage.Days[now.AddDate(0, 0, -i).Format(time.DateOnly)] = mb * 1000000
	}
	e.usage.Sessions = []takeoverUsage{{now.Unix() - 3700, now.Unix() - 3000, 316000000}, {now.Unix() - 92200, now.Unix() - 91000, 127000000}}
}
func TestUsageTransitions(t *testing.T) {
	now := time.Date(2026, 4, 30, 23, 59, 10, 0, time.Local)
	var c counters
	var err error
	u := usageTracker{usageLog: usageLog{Days: map[string]int64{}, Alerts: map[string]int{}}, read: func() (map[string]counters, error) { return map[string]counters{"usb": c}, err }}
	s := usageSource{Name: "modem", Device: "usb", IP: "10.0.0.3"}
	step := func(in, out uint64) { c = counters{in, out}; u.sample(now, s); now = now.Add(10 * time.Second) }
	step(1000, 500)
	s.Taking = true
	step(1100, 600)
	step(1200, 700)
	s.Taking = false
	step(1300, 800)
	step(1400, 900)
	step(1500, 1000)
	if len(u.Sessions) != 1 || u.Sessions[0].Bytes != 400 || u.Days["2026-04-30"] != 800 || u.Days["2026-05-01"] != 200 {
		t.Fatal(u.usageLog)
	}
	step(0, 0)
	s.Name = "changed"
	step(10000, 5000)
	now = now.Add(time.Hour)
	step(20000, 12000)
	err = errors.New("offline")
	step(21000, 12000)
	err = nil
	step(22000, 12500)
	step(22010, 12505)
	if day, month := u.totals(now); day != 215 || month != 215 {
		t.Fatal(day, month)
	}
	u.prune(now.AddDate(0, 0, 90))
	if len(u.Days) != 0 {
		t.Fatal(u.Days)
	}
}
func TestUsageBudgetAndRestart(t *testing.T) {
	n, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	if d.SetBudget(budget{-1, 20}) == nil || d.SetBudget(budget{0, 10000001}) == nil {
		t.Fatal("invalid budget")
	}
	now := time.Now()
	var cur counters
	e.usage.read = func() (map[string]counters, error) { return map[string]counters{n.USB.Device: cur}, nil }
	s := e.state()
	s.Net = *n
	e.publish(s)
	if err := d.SetBudget(budget{100, 500}); err != nil {
		t.Fatal(err)
	}
	src := source(e.state())
	cur.In = 80000000
	e.sampleUsage(now.Add(time.Second), src, false)
	if len(e.usage.alerts(now, e.cfg.Budget)) != 1 || len(e.usage.alerts(now, e.cfg.Budget)) != 0 || e.usage.title(now, e.cfg.Budget) != "日余 20M" {
		t.Fatal(e.usage)
	}
	cur.Out = 20000000
	e.sampleUsage(now.Add(2*time.Second), src, false)
	if len(e.usage.alerts(now, e.cfg.Budget)) != 1 {
		t.Fatal("limit")
	}
	e.flushUsage(now)
	e2, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	e2.usage.read = e.usage.read
	cur.In += 12345678
	e2.sampleUsage(now.Add(4*time.Second), src, false)
	if e2.cfg.Budget != e.cfg.Budget || len(e2.usage.alerts(now, e2.cfg.Budget)) != 0 || e2.usage.Days[now.Format(time.DateOnly)] != 100000000 {
		t.Fatal(e2.usage)
	}
	s.Owned = true
	if source(s).Taking {
		t.Fatal("Wi-Fi default")
	}
	s.Net.Default = s.Net.USB.Device
	if !source(s).Taking {
		t.Fatal("takeover")
	}
	s.Config.Monitor = false
	if source(s).Device != "" {
		t.Fatal("paused")
	}
	s.Config.TrayMode = trayBudget
	s.UsageTitle = e2.usage.title(now, e2.cfg.Budget)
	if !strings.Contains(trayText(s, rates{}), "日余 0M") {
		t.Fatal(s.UsageTitle)
	}
}
func TestUsagePauseSleepClear(t *testing.T) {
	n, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	var cur counters
	e.usage.read = func() (map[string]counters, error) { return map[string]counters{n.USB.Device: cur}, nil }
	s := e.state()
	s.Net = *n
	e.publish(s)
	cur.In = 42
	e.wake(true)
	cur.In = 9999
	e.wake(false)
	e.op.Lock()
	defer e.op.Unlock()
	defer func() { e.closed = true; e.schedule(0) }()
	cur.Out = 15
	e.cfg.Monitor = false
	e.publish(e.state())
	cur.Out = 9000
	e.cfg.Monitor = true
	e.publish(e.state())
	day, _ := e.usage.totals(time.Now())
	if day != 57 {
		t.Fatal(day)
	}
	if err := e.clearUsage(); err != nil {
		t.Fatal(err)
	}
	e.publish(e.state())
	if len(e.usage.Days) != 0 || e.usage.prev != cur {
		t.Fatal(e.usage)
	}
}
func TestUsageDamagedLog(t *testing.T) {
	_, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(e.usagePath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	e.loadUsage()
	e.usage.dirty = true
	e.flushUsage(time.Now())
	v, err := os.ReadFile(e.usagePath())
	if err != nil || string(v) != "{" || !e.usage.blocked {
		t.Fatal(err, string(v))
	}
}
