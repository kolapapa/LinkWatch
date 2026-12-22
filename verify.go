package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type assurance struct {
	Tunnel             tunnelReport
	Web, Route, Repair string
	At                 int64
	Busy, WebFailed    bool
}
type verifier struct {
	lastPeers  []peerResult
	cancel     context.CancelFunc
	generation uint64
	lastRepair time.Time
	alert      string
}

func (e *engine) stopVerification() {
	if e.verify.cancel != nil {
		e.verify.cancel()
		e.verify.cancel = nil
	}
	e.verify.generation++
}

func systemWeb(ctx context.Context, p Rules) (string, bool) {
	var targets []string
	for _, t := range p.Targets {
		if t.Mode == "vote" && t.Protocol == "HTTPS" {
			targets = append(targets, t.Address)
		}
	}
	if len(targets) == 0 {
		return "", false
	}
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
	var wg sync.WaitGroup
	hits := make([]bool, len(targets))
	for i, host := range targets {
		wg.Go(func() {
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+host, nil)
			if err != nil {
				return
			}
			resp, err := tr.RoundTrip(req)
			if err != nil {
				return
			}
			resp.Body.Close()
			hits[i] = resp.StatusCode >= 200 && resp.StatusCode < 400 || resp.StatusCode == 403
		})
	}
	wg.Wait()
	n := 0
	for _, ok := range hits {
		if ok {
			n++
		}
	}
	return fmt.Sprintf("HTTPS %d/%d", n, len(hits)), n == 0
}

func (e *engine) beginVerification(v *snapshot, switched, deep bool) {
	if !e.live || e.closed || e.suspended || !e.cfg.Monitor {
		return
	}
	n := v.Net
	if n.Default == "" {
		e.stopVerification()
		v.Verify = assurance{}
		return
	}
	if !switched && (v.Verify.Busy || !deep && (!e.cfg.TunnelWatch || time.Now().Unix()-v.Verify.At < 300)) {
		return
	}
	e.stopVerification()
	ctx, cancel := context.WithCancel(context.Background())
	e.verify.cancel = cancel
	id := e.verify.generation
	cfg := e.cfg
	if switched {
		v.Verify = assurance{}
	}
	v.Verify.Busy = true
	go e.verifyRoute(ctx, id, n, cfg, switched, e.verify.lastPeers)
}

func (e *engine) verifyRoute(ctx context.Context, id uint64, n network, cfg settings, switched bool, last []peerResult) {
	start := time.Now()
	steps := []time.Duration{0}
	if switched {
		steps = []time.Duration{3 * time.Second, 15 * time.Second, 30 * time.Second}
	}
	var report assurance
	report.Route = routeName(n)
	var previous tunnelReport
	for i, delay := range steps {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(start.Add(delay))):
		}
		part, stop := context.WithTimeout(ctx, 7*time.Second)
		var wg sync.WaitGroup
		wg.Go(func() { report.Web, report.WebFailed = systemWeb(part, cfg.Rules) })
		if cfg.TunnelWatch {
			wg.Go(func() { report.Tunnel = checkTunnel(part, last, cfg) })
		}
		wg.Wait()
		stop()
		if ctx.Err() != nil {
			return
		}
		if route("default") != n.Default {
			e.finishVerification(id, assurance{})
			return
		}
		if i == 1 && repairNeeded(previous, report, n, cfg) {
			report.Repair = e.rebind(ctx, id, n)
		}
		previous = report.Tunnel
		if !report.WebFailed && !report.Tunnel.Degraded {
			break
		}
	}
	report.At = time.Now().Unix()
	e.finishVerification(id, report)
}

func repairNeeded(previous tunnelReport, r assurance, n network, cfg settings) bool {
	if !cfg.TunnelRepair || !cfg.TunnelWatch || r.WebFailed || r.Web == "" || !previous.Failed || !r.Tunnel.Failed || n.VPN != "Tailscale" || n.Guard != "" {
		return false
	}
	matches := make(map[string]bool)
	for _, a := range previous.Peers {
		for _, b := range r.Tunnel.Peers {
			if a.peerID != "" && a.peerID == b.peerID {
				matches[a.peerID] = true
			}
		}
	}
	return len(matches) >= 2
}

func (e *engine) rebind(ctx context.Context, id uint64, n network) string {
	e.op.Lock()
	defer e.op.Unlock()
	if ctx.Err() != nil || id != e.verify.generation || e.stopping.Load() || e.pausing.Load() != 0 || !e.cfg.TunnelRepair || time.Since(e.verify.lastRepair) < 10*time.Minute || !n.sameEnvironment(e.sw.current()) {
		return "跳过重绑"
	}
	e.verify.lastRepair = time.Now()
	if _, err := tailscale(ctx, "debug", "rebind"); err != nil {
		return "重绑失败"
	}
	return "已重绑一次"
}

func (d *Desk) RebindTunnel() (string, error) {
	e := d.app
	if !e.live || e.state().Preview {
		return "", errors.New("演示环境不执行重绑")
	}
	if !confirm("重新绑定 Tailscale 网络？", "现有连接可能短暂中断。不会更改默认网络、DNS 或静态路由。", "重新绑定") {
		return "已取消", nil
	}
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed || e.suspended || e.stopping.Load() || e.pausing.Load() != 0 {
		return "", errors.New("当前状态不允许重绑")
	}
	n := e.sw.current()
	if n.VPN != "Tailscale" || n.Guard != "" {
		return "", errors.New("请确认分流 Tailscale 已连接且网络保护已解除")
	}
	if time.Since(e.verify.lastRepair) < 10*time.Minute {
		return "", errors.New("重绑冷却中，请稍后再试")
	}
	e.stopVerification()
	e.verify.lastRepair = time.Now()
	v := e.state()
	v.Verify = assurance{}
	_, err := tailscale(context.Background(), "debug", "rebind")
	text := "已请求 Tailscale 重新绑定"
	if err != nil {
		text = "Tailscale 重绑失败"
	}
	e.events.add(time.Now().Unix(), "tunnel", text, "手动操作", routeName(n))
	e.saveEvents(&v)
	if e.cfg.TunnelWatch {
		e.beginVerification(&v, false, true)
	}
	e.publish(v)
	return text, nil
}

func (e *engine) finishVerification(id uint64, r assurance) {
	e.op.Lock()
	defer e.op.Unlock()
	if id != e.verify.generation || e.closed || e.suspended || e.stopping.Load() {
		return
	}
	e.stopVerification()
	v := e.state()
	if len(r.Tunnel.Peers) > 0 {
		e.verify.lastPeers = r.Tunnel.Peers
	}
	for _, p := range r.Tunnel.Peers {
		e.rememberPing(p.peerID, p, r.At)
	}
	v.Verify = r
	if r.At == 0 {
		e.publish(v)
		return
	}
	alert := ""
	if r.WebFailed {
		alert = "默认出口 HTTPS 验收失败"
	}
	if r.Tunnel.Degraded {
		alert += " Tailscale · " + r.Tunnel.State
		if r.Tunnel.Issue != "" {
			alert += " · " + r.Tunnel.Issue
		}
	}
	alert = strings.TrimSpace(alert)
	if alert != e.events.TunnelAlert || r.Repair != "" {
		title := alert
		if title == "" {
			title = "连接复查已恢复"
		}
		if r.Repair != "" {
			title = r.Repair + " · " + title
		}
		e.events.add(r.At, "tunnel", title, strings.TrimSpace(r.Web+" "+r.Tunnel.Relays), r.Route)
		e.events.TunnelAlert = alert
		e.saveEvents(&v)
	}
	e.publish(v)
	if alert != e.verify.alert && e.cfg.Notify && e.notify != nil {
		if alert == "" {
			go e.notify(r.Route + " · 连接复查已恢复")
		} else {
			go e.notify(r.Route + " · " + alert)
		}
	}
	e.verify.alert = alert
}
