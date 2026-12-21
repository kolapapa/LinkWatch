package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type budget struct{ DailyMB, MonthlyMB int64 }

func (b budget) valid() bool {
	return b.DailyMB >= 0 && b.MonthlyMB >= 0 && b.DailyMB <= 10000000 && b.MonthlyMB <= 10000000
}

type takeoverUsage struct{ Start, Last, Bytes int64 }
type usageLog struct {
	Days     map[string]int64
	Sessions []takeoverUsage
	Alerts   map[string]int
}
type usageSource struct {
	Name, Device, IP string
	Taking           bool
}

func source(s snapshot) usageSource {
	l := s.Net.USB
	if !s.Config.Monitor || l.Device == "" || l.IP == "" {
		return usageSource{}
	}
	return usageSource{l.Name, l.Device, l.IP, s.Owned && s.Net.Default == l.Device}
}

type usageTracker struct {
	usageLog
	read           func() (map[string]counters, error)
	src            usageSource
	prev           counters
	at, saved      time.Time
	dirty, blocked bool
	warning        string
}

func (e *engine) usagePath() string { return filepath.Join(e.history.dir, "usage.json") }
func (e *engine) clearUsage() error {
	if err := os.Remove(e.usagePath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	e.usage = usageTracker{read: e.usage.read}
	e.loadUsage()
	return nil
}
func (e *engine) loadUsage() {
	u := &e.usage
	u.Days = map[string]int64{}
	u.Alerts = map[string]int{}
	var log usageLog
	if err := readJSON(e.usagePath(), &log); !errors.Is(err, os.ErrNotExist) {
		if err != nil || log.Days == nil || log.Alerts == nil {
			u.blocked = true
			u.warning = "用量文件无法读取，已保留原文件并暂停累计"
			return
		}
		u.usageLog = log
	}
}
func (e *engine) flushUsage(now time.Time) {
	u := &e.usage
	if !u.dirty || u.blocked {
		return
	}
	if err := saveJSON(e.usagePath(), u.usageLog); err != nil {
		u.warning = "用量保存失败，将自动重试"
		return
	}
	u.dirty = false
	u.saved = now
	u.warning = ""
}
func (u *usageTracker) totals(now time.Time) (int64, int64) {
	day := now.Format(time.DateOnly)
	var month int64
	for k, b := range u.Days {
		if strings.HasPrefix(k, day[:7]) && k <= day {
			month += b
		}
	}
	return u.Days[day], month
}
func (u *usageTracker) prune(now time.Time) {
	cut := now.AddDate(0, 0, -89).Format(time.DateOnly)
	for k := range u.Days {
		if k < cut {
			delete(u.Days, k)
			u.dirty = true
		}
	}
	for k := range u.Alerts {
		if k < cut[:7] {
			delete(u.Alerts, k)
			u.dirty = true
		}
	}
}

// Attribute a delta to the previous interval. A change of interface invalidates the baseline.
func (u *usageTracker) sample(now time.Time, next usageSource) {
	if u.blocked || u.read == nil {
		return
	}
	u.prune(now)
	old := u.src
	if old.Device == "" && next.Device == "" {
		return
	}
	all, err := u.read()
	cur, found := all[old.Device]
	gap := now.Sub(u.at)
	if err == nil && found && !u.at.IsZero() && gap >= 0 && gap <= 90*time.Second && cur.In >= u.prev.In && cur.Out >= u.prev.Out && (old.Device != next.Device || old.Name == next.Name && old.IP == next.IP) {
		delta := int64(cur.In - u.prev.In + cur.Out - u.prev.Out)
		if delta > 0 {
			key := now.Format(time.DateOnly)
			u.Days[key] += delta
			u.dirty = true
			if old.Taking {
				u.Sessions[0].Bytes += delta
			}
		}
		if old.Taking {
			u.Sessions[0].Last = now.Unix()
		}
	}
	if old.Taking && old != next {
		u.Sessions[0].Last = now.Unix()
	}
	if old != next && (next.Taking || old.Taking) {
		if next.Taking {
			u.Sessions = append([]takeoverUsage{{Start: now.Unix(), Last: now.Unix()}}, u.Sessions...)
			u.Sessions = u.Sessions[:min(20, len(u.Sessions))]
		}
		u.dirty = true
	}
	u.src = next
	u.at = time.Time{}
	if c, ok := all[next.Device]; ok && err == nil && next.Device != "" {
		u.prev = c
		u.at = now
	}
}
func (u *usageTracker) alerts(now time.Time, b budget) []string {
	day, month := u.totals(now)
	key := now.Format(time.DateOnly)
	var msgs []string
	for _, p := range []struct {
		label, key string
		used, mb   int64
	}{{"今日", key, day, b.DailyMB}, {"本月", key[:7], month, b.MonthlyMB}} {
		if p.mb == 0 {
			continue
		}
		limit := p.mb * 1000000
		level := 0
		if p.used >= limit {
			level = 100
		} else if p.used >= limit*8/10 {
			level = 80
		}
		if level > u.Alerts[p.key] {
			u.Alerts[p.key] = level
			u.dirty = true
			msgs = append(msgs, fmt.Sprintf("%s备用流量已达预算的 %d%%", p.label, level))
		}
	}
	return msgs
}
func (e *engine) sampleUsage(now time.Time, next usageSource, force bool) {
	u := &e.usage
	if u.blocked || u.read == nil {
		return
	}
	u.sample(now, next)
	if e.cfg.Notify && e.notify != nil && e.cfg.Monitor && !e.closed && !e.suspended {
		for _, msg := range u.alerts(now, e.cfg.Budget) {
			go e.notify(msg)
			force = true
		}
	}
	if force || now.Sub(u.saved) >= time.Minute {
		e.flushUsage(now)
	}
}
func (e *engine) watchUsage(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			e.op.Lock()
			if !e.closed && !e.suspended && e.cfg.Monitor {
				s := e.state()
				now := time.Now()
				e.sampleUsage(now, source(s), false)
				e.remind(s, now)
				if s.Owned || e.cfg.TrayMode == trayBudget {
					e.publish(s)
				}
			}
			e.op.Unlock()
		}
	}
}

type usageReport struct {
	Days          map[string]int64
	Sessions      []takeoverUsage
	Today, Month  int64
	Taking, Ready bool
	Warning       string
	Budget        budget
}

func (d *Desk) Usage() usageReport {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	u := &e.usage
	day, month := u.totals(time.Now())
	return usageReport{maps.Clone(u.Days), slices.Clone(u.Sessions), day, month, u.src.Taking, !u.at.IsZero(), u.warning, e.cfg.Budget}
}
func (d *Desk) SetBudget(b budget) error {
	if !b.valid() {
		return errors.New("请输入 0 至 10000000 的整数，单位 MB")
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	cfg := e.cfg
	cfg.Budget = b
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	now := time.Now()
	key := now.Format(time.DateOnly)
	if e.cfg.Budget.DailyMB != b.DailyMB {
		delete(e.usage.Alerts, key)
	}
	if e.cfg.Budget.MonthlyMB != b.MonthlyMB {
		delete(e.usage.Alerts, key[:7])
	}
	e.usage.dirty = true
	e.cfg = cfg
	s := e.state()
	e.sampleUsage(now, source(s), true)
	e.publish(s)
	return nil
}
func (u *usageTracker) title(now time.Time, b budget) string {
	if u.blocked {
		return "用量 —"
	}
	day, month := u.totals(now)
	label, v := "月用", month
	if b.MonthlyMB > 0 {
		label, v = "月余", max(0, b.MonthlyMB*1000000-month)
	}
	if b.DailyMB > 0 {
		daily := max(0, b.DailyMB*1000000-day)
		if b.MonthlyMB == 0 || daily <= v {
			label, v = "日余", daily
		}
	}
	if v > 0 && v < 1000000 {
		return label + " <1M"
	}
	if v >= 1000000000 {
		return fmt.Sprintf("%s %.2fG", label, float64(v)/1e9)
	}
	return fmt.Sprintf("%s %dM", label, v/1000000)
}
