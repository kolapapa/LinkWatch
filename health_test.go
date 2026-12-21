package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func exampleRounds(now int64) []record {
	var rows []record
	for i, hits := range []int{3, 0, 0, 3, 3} {
		r := record{At: now - 600 + int64(30*i), Kind: "巡检", Interval: 30, WiFi: mockCheck(hits), Route: "Wi-Fi", Trace: &roundTrace{Before: "Wi-Fi", After: "Wi-Fi", Voters: 3, Auto: true}}
		for j := range r.WiFi.Results {
			v := &r.WiFi.Results[j]
			v.Protocol = "HTTPS"
			v.Site = "private.invalid/secret"
			v.DNS = 4
			if hits == 0 {
				v.Problem = "HTTPS 不可达"
			} else {
				v.MS = 20 + j
			}
		}
		if i >= 2 {
			r.USB = mockCheck(3)
		}
		if i == 2 || i == 3 {
			r.Route = "备用"
			r.Trace.After = "备用"
			r.Trace.Owned = true
		}
		if i >= 3 {
			r.Trace.Before = "备用"
		}
		r.Note = []string{"Wi-Fi 可用", "Wi-Fi 故障 1/2 轮 · 等待复查", "Wi-Fi 连续两轮异常，备用验证通过", "保持备用线路 · Wi-Fi 恢复 1/2 轮", "Wi-Fi 连续两轮达标，切回 Wi-Fi"}[i]
		if i == 2 {
			r.Action = "切至备用线路"
			r.Trace.Move = "take"
			r.Trace.Path = []string{"probe", "fail", "verify", "usb"}
		}
		if i == 4 {
			r.Action = "恢复原顺序"
			r.Trace.Move = "restore"
		}
		rows = append(rows, r)
	}
	return rows
}

// The UI test uses a temporary engine. Keep the fixture entirely in memory.
func seedHealthHistory(e *engine) int64 {
	e.op.Lock()
	defer e.op.Unlock()
	now := time.Now()
	example := exampleRounds(now.Unix())
	records := append(weeklySamples(now), example...)
	for i := range records {
		for _, c := range []*check{&records[i].WiFi, &records[i].USB} {
			if !measured(*c) {
				continue
			}
			c.Results = nil
			for _, target := range e.cfg.Targets {
				if target.Mode == "vote" {
					v := result{Site: target.Address, Protocol: target.Protocol, MS: 34}
					if c.State == down {
						v.MS = 0
						v.Problem = "超时"
					}
					c.Results = append(c.Results, v)
				}
			}
		}
	}
	a := &e.history
	a.rows = append(records, a.rows...)
	for _, r := range records {
		e.events.observe(r)
		a.days.add(r)
	}
	for i := 1; i < 83; i++ {
		if i%13 == 0 {
			continue
		}
		d := now.AddDate(0, 0, -i)
		var day dayStats
		for hour := 8; hour <= 22; hour++ {
			day[hour].Good = 57
		}
		if i%7 == 0 {
			day[17].Partial = 3
		}
		if i%19 == 0 {
			day[19].Down = 3
			day[19].Takes = 1
		}
		a.days[d.Format(time.DateOnly)] = day
	}
	e.publish(e.state())
	return example[1].At
}

func TestHealthEvidence(t *testing.T) {
	cases := []struct {
		r    result
		want string
	}{
		{result{Protocol: "HTTPS", Problem: "DNS 失败"}, "域名解析"},
		{result{Protocol: "HTTPS", Problem: "证书异常", Unsafe: true}, "证书"},
		{result{Protocol: "HTTPS", Problem: "疑似认证跳转", Unsafe: true}, "认证"},
		{result{Protocol: "HTTPS", Problem: "绑定失败", Unsafe: true}, "检测条件"},
		{result{Protocol: "HTTPS", DNS: 2, Problem: "HTTPS 不可达"}, "网页探测"},
	}
	for _, tc := range cases {
		f := diagnose(check{State: down, Results: []result{tc.r, {Protocol: "ICMP", Site: "当前网关", Aux: true, MS: 3}}})
		if !strings.Contains(f.Title, tc.want) || f.Gateway != "3 ms" || f.Passed != 0 || f.Tested != 1 {
			t.Fatal(f)
		}
	}
	c := diagnose(check{State: good, Results: []result{{Protocol: "HTTP", MS: 23}}})
	if c.DNS != "未检测" || c.Gateway != "未检测" || c.Latency != 23 {
		t.Fatal(c)
	}
}

func TestHealthTraceAndManual(t *testing.T) {
	e, _, _, _ := scenario(t)
	e.cycle(false)
	before := e.state()
	count := e.streak
	e.cycle(true)
	d := &Desk{e}
	r := d.Health()
	if r.Exam == nil || r.Exam.Trace == nil || r.Exam.Trace.Move != "" || len(r.Events) != 1 || r.Events[0].Rounds != 1 || e.streak != count || before.LastAt != e.state().LastAt || e.state().Owned {
		t.Fatal(r, e.state())
	}
	e.cycle(false)
	last := e.history.rows[2].Trace
	if last.Before != "Wi-Fi" || last.After != "备用" || !last.Owned || last.Move != "take" || last.Failed || len(last.Path) == 0 {
		t.Fatal(last)
	}
}

func TestIncidentBoundariesAndExport(t *testing.T) {
	now := time.Now().Unix()
	rows := exampleRounds(now)
	start := rows[1].At
	r := analyze(rows, now)
	if len(r.Events) != 1 || r.Events[0].Status != "已恢复" || r.Events[0].Previous != rows[0].At || r.Events[0].Takes != 1 || r.Events[0].Rounds != 4 {
		t.Fatal(r.Events)
	}
	rows[1].Note = "secret"
	rows[1].Route = "secret"
	rows[1].Trace.Guard = "secret"
	manual := rows[1]
	manual.Kind = "手动"
	rows = append(rows, manual)
	for _, event := range []bool{false, true} {
		text, err := healthText(rows, start, event, now)
		if err != nil || strings.Contains(text, "secret") || !strings.Contains(text, "LinkWatch") {
			t.Fatal(text, err)
		}
	}
	if _, err := healthText(rows, 0, true, now); err == nil {
		t.Fatal("exported stale record")
	}
	rows[3].At += 600
	rows[4].At += 600
	if got := analyze(rows, now).Events[0].Status; got != "采样中断" {
		t.Fatal(got)
	}
	rows[2].WiFi.State = unknown
	if got := analyze(rows, now).Events[0].Status; got != "结果不确定" {
		t.Fatal(got)
	}
}

func TestCalendarRecoversInterruptedSave(t *testing.T) {
	now := time.Date(2026, 5, 5, 0, 0, 5, 0, time.Local)
	a := archive{dir: t.TempDir()}
	for _, at := range []time.Time{now.Add(-time.Minute), now, now.Add(time.Minute)} {
		if err := a.append(record{Kind: "巡检", At: at.Unix(), WiFi: check{State: down}}); err != nil {
			t.Fatal(err)
		}
	}
	key := now.Format(time.DateOnly)
	var stale dayStats
	stale[0].Down = 1
	if err := saveJSON(a.dayPath(key), stale); err != nil {
		t.Fatal(err)
	}
	b := archive{dir: a.dir}
	if err := b.load(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if b.days[key][0].Down != 2 || b.days["2026-05-04"][23].Down != 1 || b.calendarWarning != nil {
		t.Fatal(b.days, b.calendarWarning)
	}
}

func TestCalendarRetentionAndClear(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	a := archive{dir: dir}
	for _, i := range []int{90, 89, 8, 0} {
		if err := a.append(record{At: now.AddDate(0, 0, -i).Unix(), Kind: "巡检", WiFi: check{State: good}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"手动", "设置", "巡检"} {
		if err := a.append(record{At: now.Unix(), Kind: kind, WiFi: check{State: unknown}}); err != nil {
			t.Fatal(err)
		}
	}
	// Rebuild the newest day from legacy logs, then verify an ordinary restart.
	if err := os.Remove(a.dayPath(now.Format(time.DateOnly))); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		a = archive{dir: dir}
		if err := a.load(now); err != nil {
			t.Fatal(err)
		}
		h := a.days[now.Format(time.DateOnly)][now.Hour()]
		if len(a.days) != 3 || h.Good != 1 || h.Unknown != 1 || len(a.rows) != 4 {
			t.Fatal(len(a.days), h, len(a.rows))
		}
	}
	if err := a.clear(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json*"))
	if len(files) != 0 || len(a.days) != 0 {
		t.Fatal(files)
	}
}
