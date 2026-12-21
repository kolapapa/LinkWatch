package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type tsPeer struct {
	DNSName, HostName string
	Online, Active    bool
	TailscaleIPs      []string
	LastHandshake     time.Time
}
type tsStatus struct {
	BackendState string
	Peer         map[string]tsPeer
}
type peerResult struct {
	Name, Path string
	OK         bool
	timedOut   bool
}
type tunnelReport struct {
	State, Beijing   string
	Peers            []peerResult
	Failed, Degraded bool
}

func tailscale(ctx context.Context, args ...string) ([]byte, error) {
	part, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(part, "/Applications/Tailscale.app/Contents/MacOS/Tailscale", args...)
	if len(args) > 0 && args[0] == "ping" {
		return cmd.CombinedOutput()
	}
	return cmd.Output()
}

func recentPeers(s tsStatus, last []peerResult) []tsPeer {
	var peers []tsPeer
	for _, p := range s.Peer {
		if !p.Online || len(p.TailscaleIPs) == 0 || net.ParseIP(p.TailscaleIPs[0]) == nil {
			continue
		}
		name, _, _ := strings.Cut(p.DNSName, ".")
		if !p.Active && p.LastHandshake.IsZero() && !slices.ContainsFunc(last, func(prev peerResult) bool { return name != "" && name == prev.Name }) {
			continue
		}
		peers = append(peers, p)
	}
	slices.SortFunc(peers, func(a, b tsPeer) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		if c := b.LastHandshake.Compare(a.LastHandshake); c != 0 {
			return c
		}
		return cmp.Compare(a.DNSName, b.DNSName)
	})
	return peers[:min(3, len(peers))]
}

var pongLine = regexp.MustCompile(`(?m)^pong from .+ via (\S+) in (\S+)`)

func pingResult(name string, out []byte) peerResult {
	m := pongLine.FindSubmatch(out)
	if m == nil {
		return peerResult{Name: name, Path: "未响应", timedOut: bytes.Contains(out, []byte("timed out"))}
	}
	path := "直连"
	if strings.HasPrefix(string(m[1]), "DERP(") {
		path = "中继 " + strings.TrimSuffix(strings.TrimPrefix(string(m[1]), "DERP("), ")")
	} else if strings.Contains(string(m[1]), "relay") {
		path = "节点中继"
	}
	return peerResult{Name: name, Path: path + " · " + string(m[2]), OK: true}
}

func beijingNodes(data []byte) []string {
	var m struct {
		Regions map[string]struct {
			RegionCode string
			Nodes      []struct {
				HostName, IPv4 string
				DERPPort       int
				STUNOnly       bool
			}
		}
	}
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	var out []string
	for _, r := range m.Regions {
		if r.RegionCode != "bj" {
			continue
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
			port := n.DERPPort
			if port == 0 {
				port = 443
			}
			out = append(out, net.JoinHostPort(host, strconv.Itoa(port)))
		}
	}
	return out
}

func checkBeijing(ctx context.Context) (string, bool) {
	data, err := tailscale(ctx, "debug", "derp-map")
	if err != nil {
		return "地图读取失败", false
	}
	nodes := beijingNodes(data)
	if len(nodes) == 0 {
		return "未配置", false
	}
	for _, node := range nodes {
		start := time.Now()
		conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", node)
		if err == nil {
			conn.Close()
			return fmt.Sprintf("TCP %d ms", elapsed(start)), false
		}
	}
	return "TCP 不可达", true
}

func checkTunnel(ctx context.Context, last []peerResult) tunnelReport {
	data, err := tailscale(ctx, "status", "--json")
	var status tsStatus
	if err != nil || json.Unmarshal(data, &status) != nil {
		return tunnelReport{State: "客户端未响应", Degraded: true}
	}
	if status.BackendState != "Running" {
		return tunnelReport{State: "未连接", Degraded: true}
	}
	peers := recentPeers(status, last)
	r := tunnelReport{Peers: make([]peerResult, len(peers))}
	var wg sync.WaitGroup
	wg.Go(func() { r.Beijing, r.Degraded = checkBeijing(ctx) })
	for i, p := range peers {
		wg.Go(func() {
			name, _, _ := strings.Cut(p.DNSName, ".")
			if name == "" {
				name = p.HostName
			}
			out, _ := tailscale(ctx, "ping", "--c=1", "--timeout=2s", "--until-direct=false", p.TailscaleIPs[0])
			r.Peers[i] = pingResult(name, out)
		})
	}
	wg.Wait()
	count := 0
	for _, p := range r.Peers {
		if p.OK {
			count++
		}
	}
	r.State = fmt.Sprintf("%d/%d 台可达", count, len(peers))
	if len(peers) == 0 {
		r.State = "运行中 · 无近期在线设备"
	}
	r.Failed = len(peers) >= 2 && count == 0 && !slices.ContainsFunc(r.Peers, func(p peerResult) bool { return !p.timedOut })
	r.Degraded = r.Degraded || count < len(peers)
	return r
}
