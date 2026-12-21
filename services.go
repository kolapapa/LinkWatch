package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

type servicePlan struct {
	Hosts   []string
	Enabled bool
	Proxy   serviceProxy
}

func (p servicePlan) validate() error {
	if err := p.Proxy.validate(); err != nil {
		return err
	}
	if len(p.Hosts) > 8 || p.Enabled && len(p.Hosts) == 0 {
		return errors.New("最多监控 8 个域名，开启定时监控需至少选择一个")
	}
	for i, h := range p.Hosts {
		if !domain(h) || strings.ToLower(h) != h || strings.HasSuffix(h, ".local") {
			return errors.New("请填写公网域名，如 github.com，不含协议、端口或路径")
		}
		if slices.Contains(p.Hosts[:i], h) {
			return errors.New("该域名已添加")
		}
	}
	return nil
}

type serviceSample struct {
	At       int64
	Status   string
	MS, Code int
}
type serviceRow struct {
	Host            string
	Primary, Backup serviceSample
	Trend           []string
	failures        int
	alerted         bool
}
type serviceReport struct {
	Proxy    serviceProxy
	Enabled  bool
	Rows     []serviceRow
	Busy     bool
	Paused   bool
	Compared bool
}
type serviceMonitor struct {
	serviceReport
	next   time.Time
	cancel context.CancelFunc
	probe  func(context.Context, link, Target) result
}

func serviceStatus(r result) string {
	switch {
	case r.Problem == "疑似认证跳转":
		return "跨站或异常跳转"
	case r.Unsafe:
		return r.Problem
	case r.browserChallenge:
		return "需浏览器验证"
	case r.Code == 401 || r.Code == 403 || r.Code == 429:
		return "访问受限"
	case r.Code >= 300 && r.Code < 400 && r.Problem == "":
		return "重定向"
	case r.Code >= 200 && r.Code < 300:
		return "正常"
	case r.Problem != "":
		return r.Problem
	default:
		return "无响应"
	}
}
func (s serviceSample) ok() bool { return s.Status == "正常" || s.Status == "重定向" }
func (row *serviceRow) observe(s serviceSample, manual bool) string {
	row.Primary = s
	level := "bad"
	switch {
	case s.ok():
		level = "good"
	case s.Status == "未连接":
		level = "none"
	case s.Status == "访问受限" || s.Status == "需浏览器验证":
		level = "limited"
	}
	row.Trend = append(row.Trend, level)
	if len(row.Trend) > 24 {
		row.Trend = row.Trend[1:]
	}
	if manual {
		return ""
	}
	if s.ok() || s.Status == "未连接" || s.Status == "需浏览器验证" {
		row.failures = 0
		if row.alerted && s.ok() {
			row.alerted = false
			return "访问恢复"
		}
	} else {
		row.failures++
		if row.failures >= 2 && !row.alerted {
			row.alerted = true
			return "连续异常 · " + s.Status
		}
	}
	return ""
}

func (e *engine) stopServices() {
	m := &e.services
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
		m.Busy = false
	}
	m.next = time.Time{}
	for i := range m.Rows {
		m.Rows[i].failures = 0
	}
}
func (e *engine) resetServices() {
	m := &e.services
	if m.cancel != nil {
		m.cancel()
	}
	*m = serviceMonitor{probe: m.probe}
	for _, h := range e.cfg.Watch.Hosts {
		m.Rows = append(m.Rows, serviceRow{Host: h})
	}
}
func (d *Desk) Services() serviceReport {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	r := e.services.serviceReport
	r.Enabled = e.cfg.Watch.Enabled
	r.Proxy = e.cfg.Watch.Proxy
	r.Paused = servicesPaused(e.state().Net, r.Proxy.Mode != "", e.sw.held != nil)
	r.Rows = slices.Clone(r.Rows)
	for i := range r.Rows {
		r.Rows[i].Trend = slices.Clone(r.Rows[i].Trend)
	}
	return r
}
func (d *Desk) SaveServices(p servicePlan) error {
	p.Hosts = slices.Clone(p.Hosts)
	for i, h := range p.Hosts {
		p.Hosts[i] = strings.ToLower(strings.TrimSpace(h))
	}
	if err := p.validate(); err != nil {
		return err
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	cfg := e.cfg
	cfg.Watch = p
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	same := e.cfg.Watch.Proxy == p.Proxy && slices.Equal(e.cfg.Watch.Hosts, p.Hosts)
	e.cfg = cfg
	if same {
		e.stopServices()
		for i := range e.services.Rows {
			e.services.Rows[i].alerted = false
		}
	} else {
		e.resetServices()
	}
	e.publish(e.state())
	return nil
}
func (d *Desk) CheckServices(compare bool) error {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed || e.suspended || e.services.Busy || len(e.services.Rows) == 0 {
		return errors.New("暂时无法检测，请检查服务列表或稍后重试")
	}
	n := e.sw.current()
	if e.cfg.Watch.Proxy.Mode != "" && (compare || !proxyWiFi(n) || e.sw.held != nil) {
		return errors.New("代理检测需要 Wi-Fi 为默认出口，双线对比请切回网卡直连")
	}
	e.beginServices(n, true, compare)
	return nil
}

func servicesPaused(n network, proxy, owned bool) bool {
	if !proxy {
		return n.Guard != ""
	}
	return owned || !proxyWiFi(n) || (n.Guard != "" && n.Guard != localProxyGuard)
}

// Start under e.op, then release it for the entire network round.
func (e *engine) beginServices(n network, manual, compare bool) {
	m := &e.services
	if m.Busy || e.closed || e.suspended {
		return
	}
	proxy := e.cfg.Watch.Proxy
	if !manual {
		if servicesPaused(n, proxy.Mode != "", e.sw.held != nil) {
			e.stopServices()
			return
		}
		if !e.cfg.Monitor || !e.cfg.Watch.Enabled || time.Now().Before(m.next) {
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.Busy = true
	if !manual {
		m.next = time.Now().Add(5 * time.Minute)
	}
	run := m.probe
	if run == nil {
		run = request
	}
	label := "Wi-Fi"
	if proxy.Mode != "" {
		run = proxy.request
		label = "代理"
	}
	hosts := e.cfg.Watch.Hosts
	go func() {
		defer cancel()
		samples := make([][2]serviceSample, len(hosts))
		var wg sync.WaitGroup
		for i, h := range hosts {
			for j, l := range []link{n.WiFi, n.USB} {
				if j == 1 && !compare {
					continue
				}
				wg.Go(func() {
					s := serviceSample{At: time.Now().Unix(), Status: "未连接"}
					if l.Device != "" && l.IP != "" {
						deadline, stop := context.WithTimeout(ctx, 5*time.Second)
						defer stop()
						r := run(deadline, l, Target{Protocol: "HTTPS", Address: h, Mode: "diag"})
						s.Status = serviceStatus(r)
						s.Code = r.Code
						s.MS = r.MS
					}
					samples[i][j] = s
				})
			}
		}
		wg.Wait()
		e.op.Lock()
		defer e.op.Unlock()
		if ctx.Err() != nil {
			return
		}
		m.Busy = false
		m.cancel = nil
		m.Compared = compare
		for i, pair := range samples {
			row := &m.Rows[i]
			row.Backup = pair[1]
			if msg := row.observe(pair[0], manual); msg != "" && e.cfg.Notify && e.notify != nil {
				go e.notify(row.Host + " · " + label + " " + msg)
			}
		}
		e.publish(e.state())
	}()
}
