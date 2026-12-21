package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

func tunnelCLI() string {
	for _, path := range []string{"/Applications/Tailscale.app/Contents/MacOS/Tailscale", "/opt/homebrew/bin/tailscale", "/usr/local/bin/tailscale"} {
		if f, err := os.Stat(path); err == nil && f.Mode().IsRegular() && f.Mode()&0111 != 0 {
			return path
		}
	}
	return ""
}

type region struct {
	Latitude, Longitude *float64
	Code, Name, Source  string
	Nodes               []string
	serverNames         []string
}
type pingSample struct {
	At   int64
	US   int64
	Path string
}

func (e *engine) rememberPing(id string, p peerResult, at int64) {
	if id == "" || at == 0 || (!p.timedOut && (!p.OK || p.latency <= 0)) {
		return
	}
	if e.pingHistory == nil {
		e.pingHistory = make(map[string][]pingSample)
	}
	if len(e.pingHistory) >= 128 && len(e.pingHistory[id]) == 0 {
		var oldest string
		for k, v := range e.pingHistory {
			if oldest == "" || v[len(v)-1].At < e.pingHistory[oldest][len(e.pingHistory[oldest])-1].At {
				oldest = k
			}
		}
		delete(e.pingHistory, oldest)
	}
	us := int64(0)
	if p.OK {
		us = max(1, p.latency.Microseconds())
	}
	rows := append(e.pingHistory[id], pingSample{at, us, p.Path})
	e.pingHistory[id] = rows[max(0, len(rows)-60):]
}

type tunnelDevice struct {
	Samples                     []pingSample
	ID, Name, OS, IP, DNS, Path string
	Online, Active              bool
	Seen                        int64
}
type tunnelPanel struct {
	State, Home, MapError, MagicDNS string
	Devices                         []tunnelDevice
	Regions                         []region
	Health                          []string
	At                              int64
}

func parseRegions(data []byte) ([]region, error) {
	var m struct {
		Regions map[string]struct {
			RegionCode, RegionName string
			Latitude, Longitude    *float64
			Nodes                  []struct {
				HostName, IPv4, CertName string
				DERPPort                 int
				STUNOnly                 bool
			}
		}
	}
	if json.Unmarshal(data, &m) != nil {
		return nil, errors.New("中继地图格式无法识别")
	}
	var out []region
	for _, r := range m.Regions {
		if r.RegionCode == "" {
			continue
		}
		a := region{Code: r.RegionCode, Name: r.RegionName, Source: "官方域名"}
		if r.Latitude != nil && r.Longitude != nil {
			lat, lon := *r.Latitude, *r.Longitude
			if lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180 && (lat != 0 || lon != 0) {
				a.Latitude, a.Longitude = r.Latitude, r.Longitude
			}
		}
		for _, n := range r.Nodes {
			if n.STUNOnly || n.DERPPort < 0 || n.DERPPort > 65535 {
				continue
			}
			host := n.IPv4
			if host == "" {
				host = n.HostName
			}
			if !publicIP(host) && !domain(host) {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(n.HostName), ".tailscale.com") {
				a.Source = "自定义地址"
			}
			port := n.DERPPort
			if port == 0 {
				port = 443
			}
			a.Nodes = append(a.Nodes, net.JoinHostPort(host, strconv.Itoa(port)))
			name := n.HostName
			if n.CertName != "" {
				name = n.CertName
			}
			a.serverNames = append(a.serverNames, name)
		}
		if len(a.Nodes) > 0 {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b region) int { return cmp.Compare(a.Code, b.Code) })
	return out, nil
}
func regions(ctx context.Context) ([]region, error) {
	data, err := tailscale(ctx, "debug", "derp-map")
	if err != nil {
		return nil, errors.New("中继地图暂不可用")
	}
	return parseRegions(data)
}
func readTunnel(ctx context.Context) (tsStatus, error) {
	var s tsStatus
	if tunnelCLI() == "" {
		return s, errors.New("未发现 Tailscale 客户端")
	}
	data, _ := tailscale(ctx, "status", "--json")
	if json.Unmarshal(data, &s) != nil || s.BackendState == "" {
		return s, errors.New("客户端未响应，请检查 Tailscale 是否运行")
	}
	return s, nil
}
func deviceInfo(p tsPeer) tunnelDevice {
	name, _, _ := strings.Cut(p.DNSName, ".")
	if name == "" {
		name = p.HostName
	}
	x := tunnelDevice{ID: p.ID, Name: name, DNS: strings.TrimSuffix(p.DNSName, "."), OS: p.OS, Online: p.Online, Active: p.Active, Path: "待检测"}
	if len(p.TailscaleIPs) > 0 {
		x.IP = p.TailscaleIPs[0]
	}
	if !p.LastSeen.IsZero() {
		x.Seen = p.LastSeen.Unix()
	}
	switch {
	case !p.Online:
		x.Path = "离线"
	case p.Active && p.CurAddr != "":
		x.Path = "直连"
	case p.Active && p.PeerRelay != "":
		x.Path = "节点中继"
	case p.Active && p.Relay != "":
		x.Path = "中继 " + p.Relay
	}
	return x
}
func (d *Desk) TunnelPanel() tunnelPanel {
	if d.app.tunnelPreview != nil {
		return *d.app.tunnelPreview
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, err := readTunnel(ctx)
	p := tunnelPanel{At: time.Now().Unix(), State: s.BackendState, Home: s.Self.Relay, Health: s.Health, MagicDNS: s.MagicDNSSuffix}
	if err != nil {
		p.State = err.Error()
		return p
	}
	if s.BackendState != "Running" {
		return p
	}
	for _, v := range s.Peer {
		p.Devices = append(p.Devices, deviceInfo(v))
	}
	d.app.op.Lock()
	for i, v := range p.Devices {
		p.Devices[i].Samples = slices.Clone(d.app.pingHistory[v.ID])
	}
	d.app.op.Unlock()
	slices.SortFunc(p.Devices, func(a, b tunnelDevice) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	p.Regions, err = regions(ctx)
	if err != nil {
		p.MapError = err.Error()
	}
	return p
}

func (d *Desk) SetPeerAppearance(id, kind, alias string) error {
	alias = strings.TrimSpace(alias)
	if !validAlias(alias) {
		return errors.New("别名最多 24 个字符，且不能包含换行等控制字符")
	}
	if id == "" || len(id) > 256 || !(kind == "" || kind == "mini" || kind == "mbp" || kind == "router" || slices.Contains(kinds, kind)) {
		return errors.New("设备或图标无效")
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	cfg := e.cfg
	next, err := withEntry(cfg.PeerIcons, id, kind)
	if err != nil {
		return err
	}
	cfg.PeerIcons = next
	cfg.PeerAliases, err = withEntry(cfg.PeerAliases, id, alias)
	if err != nil {
		return err
	}
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	e.publish(e.state())
	return nil
}

func (d *Desk) PinTunnel(kind, key string, add bool) error {
	if key == "" || len(key) > 128 {
		return errors.New("标识无效")
	}
	if add {
		p := d.TunnelPanel()
		valid := kind == "peer" && slices.ContainsFunc(p.Devices, func(v tunnelDevice) bool { return v.ID == key }) || kind == "region" && slices.ContainsFunc(p.Regions, func(v region) bool { return v.Code == key })
		if !valid {
			return errors.New("设备或中继已变化，请刷新")
		}
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	cfg := e.cfg
	var list *[]string
	switch kind {
	case "peer":
		list = &cfg.PinnedPeers
	case "region":
		list = &cfg.PinnedRegions
	default:
		return errors.New("未知类型")
	}
	next := slices.DeleteFunc(slices.Clone(*list), func(x string) bool { return x == key })
	if add {
		if len(next) >= 5 {
			return errors.New("每类最多收藏 5 个")
		}
		next = append(next, key)
	}
	*list = next
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	v := e.state()
	if cfg.TunnelWatch {
		e.stopVerification()
		v.Verify = assurance{}
		e.beginVerification(&v, false, true)
	}
	e.publish(v)
	return nil
}

func (d *Desk) PingDevice(id string) (peerResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, err := readTunnel(ctx)
	if err != nil {
		return peerResult{}, err
	}
	for _, p := range s.Peer {
		if id != "" && p.ID == id && p.Online {
			v := probePeer(ctx, p)
			d.app.op.Lock()
			d.app.rememberPing(id, v, time.Now().Unix())
			d.app.op.Unlock()
			return v, nil
		}
	}
	return peerResult{}, errors.New("设备离线或已移除")
}
func probePeer(ctx context.Context, p tsPeer) peerResult {
	d := deviceInfo(p)
	if net.ParseIP(d.IP) == nil {
		return peerResult{Name: d.Name, Path: "无可用地址"}
	}
	out, _ := tailscale(ctx, "ping", "--c=1", "--timeout=2s", "--until-direct=false", d.IP)
	return pingResult(d.Name, out)
}

type relayTiming struct {
	Node             int
	ConnectUS, TLSUS int64
	Problem          string
}

func dialRelay(ctx context.Context, addr string, l *link) (net.Conn, error) {
	if l == nil {
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(host) == nil {
		ips, _, err := resolveScoped(ctx, *l, l.DNS, host, lookupOne)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("解析失败")
		}
		addr = net.JoinHostPort(ips[0], port)
	}
	return bound(ctx, *l, "tcp4", addr)
}

// Scheduled checks stop at TCP. Only an explicit diagnostic starts TLS.
func probeRelay(ctx context.Context, r region, l *link, handshake bool) relayTiming {
	if l != nil && l.IP == "" {
		return relayTiming{Problem: "未连接"}
	}
	for i, addr := range r.Nodes {
		if ctx.Err() != nil {
			return relayTiming{Problem: "检测超时"}
		}
		part, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		start := time.Now()
		conn, err := dialRelay(part, addr, l)
		connected := time.Now()
		if err != nil {
			cancel()
			if errors.Is(err, errBind) {
				return relayTiming{Problem: "无法绑定"}
			}
			continue
		}
		defer cancel()
		defer conn.Close()
		result := relayTiming{Node: i + 1, ConnectUS: max(1, connected.Sub(start).Microseconds())}
		if !handshake {
			return result
		}
		name, _, _ := net.SplitHostPort(addr)
		if i < len(r.serverNames) && r.serverNames[i] != "" {
			name = r.serverNames[i]
		}
		err = tls.Client(conn, &tls.Config{ServerName: name}).HandshakeContext(part)
		result.TLSUS = max(1, time.Since(connected).Microseconds())
		var cert *tls.CertificateVerificationError
		switch {
		case err == nil:
		case errors.As(err, &cert):
			result.Problem = "证书未通过验证"
		case part.Err() != nil:
			result.Problem = "TLS 超时"
		default:
			result.Problem = "TLS 握手失败"
		}
		return result
	}
	return relayTiming{Problem: "未连通"}
}
func regionTCP(ctx context.Context, r region, l *link) (string, bool) {
	v := probeRelay(ctx, r, l, false)
	if v.Problem != "" {
		return v.Problem, false
	}
	if v.ConnectUS < 1000 {
		return "<1 ms", true
	}
	return fmt.Sprintf("%.1f ms", float64(v.ConnectUS)/1000), true
}
func (d *Desk) ProbeRegion(code string, compare bool) ([]relayTiming, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	list, err := regions(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		if r.Code != code {
			continue
		}
		if !compare {
			return []relayTiming{probeRelay(ctx, r, nil, true)}, nil
		}
		n := inspect(d.app.state().Config)
		var wg sync.WaitGroup
		values := make([]relayTiming, 2)
		for i, l := range []*link{&n.WiFi, &n.USB} {
			wg.Go(func() { values[i] = probeRelay(ctx, r, l, true) })
		}
		wg.Wait()
		return values, nil
	}
	return nil, errors.New("中继已变化，请刷新")
}
func (*Desk) TunnelDiagnostics() map[string]string {
	out := map[string]string{}
	path := tunnelCLI()
	if path == "" {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	data, _ := exec.CommandContext(ctx, path, "netcheck").CombinedOutput()
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "*")), ":")
		if !ok {
			continue
		}
		value, _, _ = strings.Cut(strings.TrimSpace(value), ",")
		switch key {
		case "UDP", "IPv4", "IPv6", "MappingVariesByDestIP", "Nearest DERP":
			out[key] = value
		}
	}
	return out
}
