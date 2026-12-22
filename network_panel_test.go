package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEventCompression(t *testing.T) {
	var l eventLog
	r := record{Kind: "巡检", Route: "Wi-Fi", At: 100, Interval: 30, WiFi: mockCheck(3)}
	if l.observe(r) {
		t.Fatal("healthy sample visible")
	}
	r.WiFi = mockCheck(0)
	for i := range 390 {
		r.At += 30
		if !l.observe(r) {
			t.Fatal(i)
		}
	}
	if len(l.Items) != 1 || l.Items[0].Rounds != 390 {
		t.Fatal(l.Items)
	}
	l.add(r.At, "tunnel", "异常", "", "Wi-Fi")
	r.At += 30
	r.WiFi = mockCheck(3)
	l.observe(r)
	r.At += 30
	l.observe(r)
	if len(l.Items) != 3 || l.Items[2].Title != "Wi-Fi 检测恢复" {
		t.Fatal(l.Items)
	}
	r.At += 30
	r.Kind = "手动"
	r.WiFi = mockCheck(0)
	if l.observe(r) {
		t.Fatal("manual counted")
	}
	r.Kind = "巡检"
	r.Action = "切至备用线路"
	r.Route = "USB"
	l.observe(r)
	if l.Items[3].Kind != "switch" {
		t.Fatal(l.Items)
	}
}
func TestEventStorage(t *testing.T) {
	e, _, _, _ := scenario(t)
	d := Desk{app: e}
	now := time.Now()
	e.events.add(now.AddDate(0, 0, -91).Unix(), "network", "old", "", "")
	e.events.add(now.Unix(), "tunnel", "recent", "", "")
	v := e.state()
	e.saveEvents(&v)
	e.loadEvents()
	e.loadEvents()
	events := d.Events()
	if len(events) != 1 || events[0].Title != "recent" {
		t.Fatal(events)
	}
	events[0].Title = "changed"
	if d.Events()[0].Title != "recent" {
		t.Fatal("shared slice")
	}
}
func TestPeerAppearance(t *testing.T) {
	_, sw := fixture(t)
	e, err := openEngine(*sw)
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	if d.SetPeerAppearance("d1", "bad", "") == nil || d.SetPeerAppearance("", "mini", "") == nil || d.SetPeerAppearance("d1", "mini", "a\nb") == nil || d.SetPeerAppearance("d1", "mini", "1234567890123456789012345") == nil {
		t.Fatal("invalid icon or ID")
	}
	if err := d.SetPeerAppearance("d1", "mbp", "  办公电脑  "); err != nil {
		t.Fatal(err)
	}
	previous := e.state().Config
	again, err := openEngine(*sw)
	if err != nil || again.cfg.PeerIcons["d1"] != "mbp" || again.cfg.PeerAliases["d1"] != "办公电脑" {
		t.Fatal("icon persistence", err)
	}
	if err := d.SetPeerAppearance("d1", "", " "); err != nil || e.state().Config.PeerIcons != nil || e.state().Config.PeerAliases != nil || previous.PeerIcons["d1"] != "mbp" || previous.PeerAliases["d1"] != "办公电脑" {
		t.Fatal("reset icon", err)
	}
}

func TestPinSelection(t *testing.T) {
	e, _, _, _ := scenario(t)
	e.tunnelPreview = &tunnelPanel{Devices: []tunnelDevice{{ID: "id1"}}, Regions: []region{{Code: "custom"}}}
	d := Desk{app: e}
	if d.PinTunnel("peer", "not-found", true) == nil {
		t.Fatal("accepted invalid ID")
	}
	for _, k := range []string{"peer", "region"} {
		key := "id1"
		if k == "region" {
			key = "custom"
		}
		for range 2 {
			if err := d.PinTunnel(k, key, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	var cfg settings
	if err := readJSON(e.configPath(), &cfg); err != nil || !slices.Equal(cfg.PinnedPeers, []string{"id1"}) || !slices.Equal(cfg.PinnedRegions, []string{"custom"}) {
		t.Fatal(err, cfg)
	}
	s := tsStatus{Peer: map[string]tsPeer{"1": {ID: "id1", Online: false}, "2": {ID: "id2", Online: true, Active: true}}}
	p := monitoredPeers(s, nil, cfg.PinnedPeers)
	if len(p) != 1 || p[0].Online {
		t.Fatal(p)
	}
	if err := d.PinTunnel("peer", "id1", false); err != nil || len(e.cfg.PinnedPeers) != 0 {
		t.Fatal(err)
	}
}
func TestRegionCoordinates(t *testing.T) {
	regions, err := parseRegions([]byte(`{"Regions":{"1":{"RegionCode":"a","Latitude":0,"Longitude":21.1,"Nodes":[{"HostName":"example.org"}]},"2":{"RegionCode":"b","Latitude":91,"Longitude":11,"Nodes":[{"HostName":"example.org"}]},"3":{"RegionCode":"c","Latitude":0,"Longitude":0,"Nodes":[{"HostName":"example.org"}]},"4":{"RegionCode":"d","Nodes":[{"HostName":"example.org"}]}}}`))
	if err != nil || len(regions) != 4 {
		t.Fatal(regions, err)
	}
	if regions[0].Latitude == nil || *regions[0].Latitude != 0 || regions[0].Longitude == nil || *regions[0].Longitude != 21.1 {
		t.Fatal(regions[0])
	}
	for _, r := range regions[1:] {
		if r.Latitude != nil || r.Longitude != nil {
			t.Fatal(r)
		}
	}
}
func TestDERPMapAndPath(t *testing.T) {
	nodes, err := parseRegions([]byte(`{"Regions":{"1000":{"RegionCode":"lab","Nodes":[{"HostName":"relay.example.com","DERPPort":8443}]},"1":{"RegionCode":"a","Nodes":[{"HostName":"example.tailscale.com"}]}}}`))
	if err != nil || len(nodes) != 2 || nodes[0].Nodes[0] != "example.tailscale.com:443" || nodes[1].Nodes[0] != "relay.example.com:8443" {
		t.Fatal(nodes, err)
	}
	p := tsPeer{Online: true, Relay: "lab"}
	if deviceInfo(p).Path != "待检测" {
		t.Fatal("home relay is not active path")
	}
	p.Active = true
	if !strings.Contains(deviceInfo(p).Path, "lab") {
		t.Fatal(p)
	}
	p.CurAddr = "addr"
	if deviceInfo(p).Path != "直连" {
		t.Fatal(p)
	}
}
func TestPeerSamples(t *testing.T) {
	e := new(engine)
	p := pingResult("sample", []byte("pong from sample (100.64.0.1) via DERP(example) in 1.3ms"))
	for i := range 65 {
		e.rememberPing("first", p, int64(i+1))
	}
	e.rememberPing("first", peerResult{Path: "离线"}, 66)
	e.rememberPing("first", pingResult("sample", []byte("cli failure")), 67)
	e.rememberPing("second", pingResult("sample", []byte("timed out")), 68)
	a, b := e.pingHistory["first"], e.pingHistory["second"]
	if len(a) != 60 || a[0].At != 6 || a[59].US != 1300 || len(b) != 1 || b[0].US != 0 {
		t.Fatal(a, b)
	}
}
func TestTailscaleCommandUsesCLI(t *testing.T) {
	t.Setenv("TAILSCALE_BE_CLI", "0")
	for _, arg := range []string{"status", "debug", "ping", "netcheck"} {
		cmd := tailscaleCommand(t.Context(), "/usr/local/bin/tailscale", arg)
		if !slices.Contains(cmd.Environ(), "TAILSCALE_BE_CLI=1") || os.Getenv("TAILSCALE_BE_CLI") != "0" {
			t.Fatalf("%s must force CLI mode only for the child process", arg)
		}
	}
}

func TestLiveTunnelDesktopLaunch(t *testing.T) {
	if os.Getenv("LINKWATCH_LIVE") != "1" {
		t.Skip()
	}
	for _, key := range []string{"SHLVL", "TERM", "TERM_PROGRAM", "TAILSCALE_BE_CLI"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	panel := (&Desk{app: e}).TunnelPanel()
	t.Logf("state=%s peers=%d regions=%d", panel.State, len(panel.Devices), len(panel.Regions))
	if panel.State != "Running" || len(panel.Regions) == 0 {
		t.Fatal("Tailscale status or relay map unavailable without a terminal")
	}
}

func TestLiveNetworkPanel(t *testing.T) {
	if os.Getenv("LINKWATCH_LIVE") != "1" {
		t.Skip()
	}
	e, err := newEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := Desk{app: e}
	p := d.TunnelPanel()
	t.Log(p.State, len(p.Devices), len(p.Regions))
	if p.State != "Running" || len(p.Regions) == 0 {
		t.Fatal("client unavailable")
	}
	for _, v := range p.Devices {
		if v.Online && v.Active {
			r, err := d.PingDevice(v.ID)
			t.Log(r.Path, err)
			break
		}
	}
	if p.Home != "" {
		r, err := d.ProbeRegion(p.Home, true)
		t.Log("home", p.Home, r, err)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Log(d.TunnelDiagnostics())
	n := inspect(settings{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	r := request(ctx, n.WiFi, defaults().Targets[0])
	t.Log("status, total ms, TCP/TLS/wait µs", r.Code, r.MS, r.TCPus, r.TLSus, r.WaitUs)
	if r.Problem == "" && (r.TCPus == 0 || r.TLSus == 0 || r.WaitUs == 0) {
		t.Fatal("missing timing")
	}
}
