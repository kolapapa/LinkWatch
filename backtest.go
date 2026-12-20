package main

import "time"

type backtestResult struct {
	Name                                               string
	Rules                                              Rules
	Used, Skipped, Missing, Protected, Takes, Restores int
	LastTake                                           int64
}
type policyComparison struct {
	Total, Actual int
	Results       []backtestResult
}

// Keep custom protocols, vote thresholds and timeouts when changing round counts.
func roundPreset(p Rules, fail, verify, recover int) Rules {
	p.Failures, p.BackupRounds, p.Recoveries = fail, verify, recover
	p.FailWindow, p.RecoveryWindow = 0, 0
	return p
}
func targetMatches(t Target, r result) bool {
	site := t.Address
	if t.Protocol == "DNS" && t.Server != "" {
		site += " @ " + t.Server
	}
	return t.Protocol == r.Protocol && site == r.Site
}
func recordedCheck(p Rules, c check, allowSingle bool) (check, bool) {
	if c.State == absent {
		return c, true
	}
	if !measured(c) {
		return check{}, false
	}
	items := primaryResults(c.Results)
	if allowSingle && !p.fullRound() && len(items) == 1 && c.State == good && items[0].Problem == "" && !items[0].Unsafe {
		for _, t := range p.Targets {
			if t.Mode == "vote" && targetMatches(t, items[0]) {
				return c, true
			}
		}
	}
	if len(items) != p.voters() {
		return check{}, false
	}
	i := 0
	for _, t := range p.Targets {
		if t.Mode == "vote" {
			if !targetMatches(t, items[i]) {
				return check{}, false
			}
			i++
		}
	}
	c.State = p.classifyRound(items)
	return c, c.State != unknown
}
func backtest(name string, p Rules, rows []record) backtestResult {
	out := backtestResult{Name: name, Rules: p}
	var counts streak
	var history switchHistory
	var owned bool
	var due, previous int64
	for _, r := range rows {
		if r.Kind != "巡检" {
			if r.Kind == "设置" || r.Kind == "系统" {
				counts = streak{}
				owned = false
			}
			continue
		}
		if r.At > due || r.At < previous {
			counts = streak{}
			owned = false
		}
		previous = r.At
		due = r.At + int64(max(1, r.Interval)+65)
		w, ok := recordedCheck(p, r.WiFi, !owned && counts.Failed == 0)
		if !ok || r.Trace == nil || r.Trace.Failed {
			out.Skipped++
			counts = streak{}
			owned = false
			continue
		}
		guard := history.guard(r.At, owned, r.Trace.Guard)
		if !owned && guard == "" && r.Trace.Before != "Wi-Fi" {
			guard = "未记录 Wi-Fi 出口"
		}
		u, verified := recordedCheck(p, r.USB, false)
		if !p.hasTCPHistory(w, u, verified) {
			out.Missing++
			counts = streak{}
			owned = false
			continue
		}
		need := counts.needBackup(p, owned, p.effectiveWiFi(w, u))
		if need && guard != "" {
			out.Protected++
		}
		if (need && guard == "" || owned) && !verified {
			out.Missing++
			counts = streak{}
			owned = false
			continue
		}
		d := p.decide(counts, owned, w, u, guard, true)
		counts = d.Counts
		out.Used++
		history.track(r.At, d.Move)
		switch d.Move {
		case "take":
			out.Takes++
			out.LastTake = r.At
			owned = true
		case "restore":
			out.Restores++
			owned = false
		}
	}
	return out
}
func (d *Desk) Backtest(draft Rules) (policyComparison, error) {
	var c policyComparison
	if err := draft.validate(); err != nil {
		return c, err
	}
	rows := d.History(time.Now().Add(-week).Unix())
	for _, r := range rows {
		if r.Kind == "巡检" {
			c.Total++
			if tookOver(r) {
				c.Actual++
			}
		}
	}
	c.Results = []backtestResult{
		backtest("生效策略", d.app.state().Config.Rules, rows),
		backtest("当前草稿", draft, rows),
		backtest("快速响应", roundPreset(draft, 1, 1, 2), rows),
		backtest("均衡", roundPreset(draft, 2, 1, 2), rows),
		backtest("稳健", roundPreset(draft, 3, 2, 3), rows),
	}
	return c, nil
}
