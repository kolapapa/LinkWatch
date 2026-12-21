package main

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func seedServiceSamples(e *engine) {
	e.op.Lock()
	defer e.op.Unlock()
	m := &e.services
	m.Compared = e.cfg.Watch.Proxy.Mode == ""
	for i := range m.Rows {
		r := &m.Rows[i]
		for j := range 24 {
			s := serviceSample{At: time.Now().Unix(), Status: "正常", MS: []int{83, 154, 246, 64}[i], Code: 200}
			if i == 1 && j >= 21 {
				s.Status = "访问受限"
				s.Code = 403
			}
			if i == 2 && (j == 7 || j == 8) {
				s.Status = "DNS 失败"
			}
			if i == 2 && j == 23 && !m.Compared {
				s.Status, s.Code = "需浏览器验证", 403
			}
			r.observe(s, true)
		}
		r.Backup = serviceSample{At: r.Primary.At, Status: "正常", MS: []int{127, 113, 111, 97}[i], Code: 200}
	}
	e.publish(e.state())
}
func TestServicePlan(t *testing.T) {
	_, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	if d.Services().Enabled || len(d.Services().Rows) > 0 {
		t.Fatal("opt in")
	}
	for _, hosts := range [][]string{{"localhost"}, {"name.local"}, {"https://example.org"}, {"example.com/path"}, {"10.0.0.2"}, {"A.com", "a.com"}, nil, make([]string, 9)} {
		if d.SaveServices(servicePlan{Hosts: hosts, Enabled: true}) == nil {
			t.Fatal(hosts)
		}
	}
	if err := d.SaveServices(servicePlan{Hosts: []string{" Example.COM "}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	e, err = openEngine(*sw)
	if err != nil || !e.cfg.Watch.Enabled || !slices.Equal(e.cfg.Watch.Hosts, []string{"example.com"}) {
		t.Fatal(err)
	}
}
func TestServiceRounds(t *testing.T) {
	n, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	if err := d.SaveServices(servicePlan{Hosts: []string{"example.com"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	e.services.probe = func(_ context.Context, l link, target Target) result {
		calls.Add(1)
		if target.Protocol != "HTTPS" || target.Mode != "diag" {
			t.Error(target)
		}
		if l.Device == "u0" {
			return result{Code: 403, MS: 43}
		}
		return result{Code: 200, MS: 32}
	}
	wait := func() serviceRow {
		t.Helper()
		for range 1000 {
			r := d.Services()
			if !r.Busy {
				return r.Rows[0]
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("timeout")
		return serviceRow{}
	}
	e.op.Lock()
	n.Guard = "VPN"
	e.beginServices(*n, false, false)
	n.Guard = ""
	if e.services.Busy {
		t.Fatal("protected round started")
	}
	e.cfg.Monitor = false
	e.beginServices(*n, false, false)
	if e.services.Busy {
		t.Fatal("paused round started")
	}
	e.cfg.Monitor = true
	e.beginServices(*n, false, false)
	e.op.Unlock()
	if r := wait(); calls.Load() != 1 || r.Backup.At != 0 || !r.Primary.ok() {
		t.Fatal(r)
	}
	e.op.Lock()
	e.beginServices(*n, false, false)
	e.op.Unlock()
	if wait().Primary.MS != 32 || calls.Load() != 1 {
		t.Fatal("interval")
	}
	if err := d.CheckServices(true); err != nil {
		t.Fatal(err)
	}
	if r := wait(); r.Backup.Status != "访问受限" || calls.Load() != 3 || len(e.history.rows) != 0 || e.sw.held != nil {
		t.Fatal(r)
	}
	n.USB = link{}
	if err := d.CheckServices(true); err != nil {
		t.Fatal(err)
	}
	if r := wait(); r.Backup.Status != "未连接" || calls.Load() != 4 {
		t.Fatal(r)
	}
	started := make(chan struct{})
	done := make(chan struct{})
	e.services.probe = func(ctx context.Context, _ link, _ Target) result {
		close(started)
		<-ctx.Done()
		close(done)
		return result{Code: 500}
	}
	if err := d.CheckServices(false); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := d.SaveServices(servicePlan{Hosts: []string{"new.example.com"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("not canceled")
	}
	if r := wait(); r.Primary.At != 0 || r.Host != "new.example.com" {
		t.Fatal(r)
	}
}
func TestServiceProxy(t *testing.T) {
	for _, p := range []serviceProxy{{"http", "http://host", 7890}, {"socks5", "a@b.com", 80}, {"http", "localhost", 0}, {"socks5", "localhost", 65536}, {"bad", "", 0}, {"system", "localhost", 7890}} {
		if p.validate() == nil {
			t.Fatal(p)
		}
	}
	p := serviceProxy{"socks5", "::1", 1080}
	if p.validate() != nil || p.endpoint(nil).String() != "socks5://[::1]:1080" {
		t.Fatal(p)
	}
	_, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	plan := servicePlan{Hosts: []string{"example.org"}, Enabled: true}
	if err = d.SaveServices(plan); err != nil {
		t.Fatal(err)
	}
	e.services.Rows[0].observe(serviceSample{Status: "正常", At: 1}, true)
	plan.Proxy = serviceProxy{"http", "127.0.0.1", 7890}
	if err = d.SaveServices(plan); err != nil {
		t.Fatal(err)
	}
	r := d.Services()
	if r.Proxy != plan.Proxy || len(r.Rows[0].Trend) != 0 || d.CheckServices(true) == nil {
		t.Fatal(r)
	}
	n := sw.current()
	n.Default = n.WiFi.Device
	n.Guard = localProxyGuard
	if servicesPaused(n, true, false) || !servicesPaused(n, false, false) || !servicesPaused(n, true, true) {
		t.Fatal("proxy and switching guards")
	}
	n.Guard = "VPN"
	if !servicesPaused(n, true, false) {
		t.Fatal("VPN protection")
	}
	n.Guard = ""
	n.Default = n.USB.Device
	e.beginServices(n, false, false)
	if e.services.Busy {
		t.Fatal("proxy on backup")
	}
	again, err := openEngine(*sw)
	if err != nil || again.cfg.Watch.Proxy != plan.Proxy {
		t.Fatal("proxy preference", err)
	}
}

func TestServiceChallenge(t *testing.T) {
	resp := &http.Response{StatusCode: 403, Header: make(http.Header)}
	if serviceStatus(classifyWebResponse(result{}, resp, "example.org")) != "访问受限" {
		t.Fatal("ordinary 403")
	}
	resp.Header.Set("Cf-Mitigated", "challenge")
	r := classifyWebResponse(result{}, resp, "example.org")
	s := serviceSample{Code: r.Code, Status: serviceStatus(r)}
	if s.Status != "需浏览器验证" || s.ok() || r.Unsafe || r.Problem != "" {
		t.Fatal(r, s)
	}
	row := serviceRow{failures: 1}
	if row.observe(s, false) != "" || row.observe(s, false) != "" || row.failures != 0 || row.Trend[0] != "limited" {
		t.Fatal(row)
	}
	row.alerted = true
	if row.observe(s, false) != "" || !row.alerted {
		t.Fatal("false recovery")
	}
}

func TestServiceAlerts(t *testing.T) {
	r := serviceRow{Host: "example.com"}
	bad := serviceSample{Status: "DNS 失败"}
	ok := serviceSample{Status: "正常"}
	if r.observe(bad, false) != "" || r.observe(ok, true) != "" || r.observe(bad, false) == "" || r.observe(bad, false) != "" || r.observe(ok, false) == "" || r.observe(ok, false) != "" {
		t.Fatal(r)
	}
	for range 30 {
		r.observe(ok, true)
	}
	if len(r.Trend) != 24 {
		t.Fatal(r)
	}
}
