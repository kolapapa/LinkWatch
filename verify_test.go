package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDNSIncidentWithoutCache(t *testing.T) {
	e, n, _, _ := scenario(t)
	e.measure = func(l link, _ int, full, manual bool, p Rules) check {
		if l.Device != n.WiFi.Device {
			t.Fatal("unexpected takeover verification")
		}
		c := check{State: down}
		for _, s := range []string{"www.baidu.com", "www.qq.com", "www.163.com"} {
			c.Results = append(c.Results, result{Site: s, Protocol: "HTTPS", Problem: "DNS 失败"})
		}
		c.Results = append(c.Results, result{Site: "www.baidu.com @ 114.114.114.114", Protocol: "DNS", Aux: true, diagnosticIP: "203.0.113.4"})
		e.refs.checkDNS(t.Context(), l, &c, func(ctx context.Context, x link, site, ip string) error {
			if x != l || site != "www.baidu.com" || ip != "203.0.113.4" {
				t.Error(site, ip)
			}
			return nil
		})
		if c.State != unknown || !c.Results[0].TLSProof || p.passes(c, 2) {
			t.Fatal(c)
		}
		data, _ := json.Marshal(c)
		if strings.Contains(string(data), "203.0.113.4") {
			t.Fatal("address persisted")
		}
		return c
	}
	for range 4 {
		e.cycle(false)
	}
	if e.state().Owned || e.streak.Failed != 0 {
		t.Fatal(e.state().Last)
	}
}

func TestReminderSchedule(t *testing.T) {
	e, _, _, _ := scenario(t)
	e.cycle(false)
	e.cycle(false)
	s := e.state()
	s.Config.Monitor = true
	if !strings.Contains(trayText(s, rates{}), "<1m") {
		t.Fatal(trayText(s, rates{}))
	}
	e.cfg.Notify = true
	ch := make(chan string, 10)
	e.notify = func(msg string) { ch <- msg }
	for _, m := range []int64{4, 5, 6, 15, 15, 30, 59, 60, 61, 119, 120} {
		e.remind(s, time.Unix(e.since+m*60, 0))
	}
	for range 5 {
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal("missing reminder")
		}
	}
	e.mutedUntil = e.since + 200*60
	e.remind(s, time.Unix(e.since+180*60, 0))
	if e.reminded != 180 || len(ch) != 0 {
		t.Fatal("duplicate reminder")
	}
}

func TestPreviousPeers(t *testing.T) {
	s := tsStatus{Peer: map[string]tsPeer{"key": {DNSName: "phone.example.", Online: true, TailscaleIPs: []string{"100.64.0.8"}}}}
	if len(recentPeers(s, nil)) != 0 || len(recentPeers(s, []peerResult{{Name: "phone"}})) != 1 {
		t.Fatal("lost active peer after a rebind")
	}
}

func TestTunnelEvidence(t *testing.T) {
	for _, path := range []string{"DERP(bj)", "192.0.2.1:12345"} {
		r := pingResult("example", []byte("pong from example (100.64.0.1) via "+path+" in 24ms\ndirect connection not established"))
		if !r.OK || !strings.Contains(r.Path, "24ms") {
			t.Fatal(r)
		}
	}
	if pingResult("example", []byte("cli error")).timedOut {
		t.Fatal("cli failure is not a timeout")
	}
	regions, err := parseRegions([]byte(`{"Regions":{"7":{"RegionCode":"bj","Nodes":[{"IPv4":"203.0.113.8","DERPPort":8443},{"HostName":"example.org","STUNOnly":true}]}}}`))
	if err != nil || len(regions) != 1 {
		t.Fatal(err, regions)
	}
	nodes := regions[0].Nodes
	if len(nodes) != 1 || nodes[0] != "203.0.113.8:8443" {
		t.Fatal(nodes)
	}
	n := network{VPN: "Tailscale"}
	cfg := settings{TunnelWatch: true, TunnelRepair: true}
	a := tunnelReport{Failed: true, Peers: []peerResult{{Name: "one", peerID: "a"}, {Name: "two", peerID: "b"}}}
	r := assurance{Web: "HTTPS 3/3", Tunnel: a}
	if !repairNeeded(a, r, n, cfg) {
		t.Fatal("multi-peer outage")
	}
	for _, tc := range []string{"guard", "disabled", "web", "offline", "single", "newpeers", "duplicate", "unknown"} {
		b, v, x := r, n, cfg
		switch tc {
		case "guard":
			v.Guard = "VPN"
		case "disabled":
			x.TunnelRepair = false
		case "web":
			b.WebFailed = true
		case "offline":
			v.VPN = ""
		case "single":
			b.Tunnel.Peers = a.Peers[:1]
		case "newpeers":
			b.Tunnel.Peers = []peerResult{{Name: "one", peerID: "c"}, {Name: "two", peerID: "d"}}
		case "duplicate":
			b.Tunnel.Peers = []peerResult{a.Peers[0], a.Peers[0]}
		case "unknown":
			b.Web = ""
		}
		if repairNeeded(a, b, v, x) {
			t.Fatal(tc)
		}
	}
}

func TestCanceledVerification(t *testing.T) {
	e, _, _, _ := scenario(t)
	before := e.state()
	id := e.verify.generation
	e.stopVerification()
	e.finishVerification(id, assurance{At: 42, WebFailed: true})
	if e.state().Verify.At != before.Verify.At {
		t.Fatal("published stale result")
	}
	if err := e.configure("tunnelRepair", 1); err != nil || !e.cfg.TunnelWatch {
		t.Fatal(err)
	}
	if err := e.configure("tunnelWatch", 0); err != nil || e.cfg.TunnelRepair {
		t.Fatal(err)
	}
}

func TestLiveAssurance(t *testing.T) {
	if os.Getenv("LINKWATCH_LIVE") != "1" {
		t.Skip()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	r := checkTunnel(ctx, nil, settings{})
	web, failed := systemWeb(ctx, defaults())
	t.Log(web, r.State, r.Relays)
	for _, p := range r.Peers {
		t.Log(p.Path)
	}
	if failed || r.Failed || ctx.Err() != nil {
		t.Fatal("verification failed")
	}
}
