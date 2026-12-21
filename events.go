package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type eventItem struct {
	Fault                      bool
	At, End                    int64
	Kind, Title, Detail, Route string
	Rounds                     int
}

type eventLog struct {
	Items       []eventItem
	LastRound   int64
	LastDelay   int
	TunnelAlert string
	blocked     bool
}

func (e *engine) eventsPath() string { return filepath.Join(e.history.dir, "events.json") }
func (e *engine) loadEvents() {
	var log eventLog
	if err := readJSON(e.eventsPath(), &log); err != nil && !errors.Is(err, os.ErrNotExist) {
		e.view.Warning += " 事件记录无法读取，已保留原文件"
		e.events.blocked = true
		return
	}
	e.events = log
	for _, r := range e.history.rows {
		if r.At > log.LastRound {
			e.events.observe(r)
		}
	}
	e.saveEvents(&e.view)
}
func (e *engine) saveEvents(v *snapshot) {
	if e.events.blocked {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -90).Unix()
	e.events.Items = slices.DeleteFunc(e.events.Items, func(x eventItem) bool { return x.End < cutoff })
	if err := saveJSON(e.eventsPath(), e.events); err != nil {
		v.Warning = "事件保存失败，原始记录仍可在高级诊断中查看"
	}
}
func (l *eventLog) add(at int64, kind, title, detail, route string) {
	l.Items = append(l.Items, eventItem{At: at, End: at, Kind: kind, Title: title, Detail: detail, Route: route, Rounds: 1})
}
func (l *eventLog) observe(r record) bool {
	if r.Kind != "巡检" {
		return false
	}
	prev, delay := l.LastRound, l.LastDelay
	l.LastRound, l.LastDelay = r.At, r.Interval
	switch {
	case tookOver(r):
		l.add(r.At, "switch", "已切至 "+r.Route, r.Note, r.Route)
	case r.Action == "恢复原顺序" || r.Action == "默认出口变化":
		l.add(r.At, "switch", r.Action+" · "+r.Route, r.Note, r.Route)
	case r.Action == "切换保护" || r.Action == "备用线路已断开" || r.Action == "备用线路已连接":
		l.add(r.At, "network", r.Action, r.Note, r.Route)
	case r.WiFi.State != good || r.WiFi.TCPState == down || (r.Trace != nil && r.Trace.Owned && r.USB.State == down):
		title := diagnose(r.WiFi).Title
		if r.WiFi.TCPState == down && r.WiFi.State == good {
			title = "Wi-Fi 关键服务不可达"
		}
		if r.Trace != nil && r.Trace.Owned && r.USB.State == down {
			title = "备用出口检测异常"
		}
		if len(l.Items) > 0 && r.At >= prev && r.At-prev <= int64(delay+65) {
			for i := len(l.Items) - 1; i >= 0; i-- {
				x := &l.Items[i]
				if x.Kind == "tunnel" {
					continue
				}
				if x.Kind == "network" && x.Title == title && x.End == prev && x.Route == r.Route {
					x.End = r.At
					x.Rounds++
					x.Detail = r.Note
					return true
				}
				break
			}
		}
		l.add(r.At, "network", title, r.Note, r.Route)
		l.Items[len(l.Items)-1].Fault = true
	default:
		for i := len(l.Items) - 1; i >= 0; i-- {
			x := l.Items[i]
			if x.Kind == "tunnel" {
				continue
			}
			if x.Fault && x.End == prev && r.At >= prev && r.At-prev <= int64(delay+65) {
				l.add(r.At, "network", "Wi-Fi 检测恢复", r.Note, r.Route)
				return true
			}
			break
		}
		return false
	}
	return true
}
func (d *Desk) Events() []eventItem {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	cutoff := time.Now().AddDate(0, 0, -90).Unix()
	out := slices.DeleteFunc(slices.Clone(e.events.Items), func(x eventItem) bool { return x.End < cutoff })
	slices.Reverse(out)
	return out
}
