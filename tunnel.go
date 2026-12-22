package main

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type tsPeer struct {
	ID, OS, Relay, PeerRelay, CurAddr string
	DNSName, HostName                 string
	Online, Active                    bool
	TailscaleIPs                      []string
	LastHandshake, LastSeen           time.Time
}
type tsStatus struct {
	BackendState, MagicDNSSuffix string
	Health                       []string
	Self                         tsPeer
	Peer                         map[string]tsPeer
}
type peerResult struct {
	latency    time.Duration
	Name, Path string
	OK         bool
	peerID     string
	timedOut   bool
}
type tunnelReport struct {
	State, Relays, Issue string
	Peers                []peerResult
	Failed, Degraded     bool
}

func tailscaleCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	// The macOS app binary otherwise opens its GUI when launched without a shell.
	cmd.Env = append(cmd.Environ(), "TAILSCALE_BE_CLI=1")
	return cmd
}

func tailscale(ctx context.Context, args ...string) ([]byte, error) {
	part, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := tailscaleCommand(part, tunnelCLI(), args...)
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
	duration, _ := time.ParseDuration(string(m[2]))
	return peerResult{Name: name, Path: path + " · " + string(m[2]), OK: true, latency: duration}
}
func monitoredPeers(s tsStatus, last []peerResult, pins []string) []tsPeer {
	if len(pins) == 0 {
		return recentPeers(s, last)
	}
	var peers []tsPeer
	for _, id := range pins[:min(len(pins), 5)] {
		for _, p := range s.Peer {
			if id != "" && id == p.ID {
				peers = append(peers, p)
				break
			}
		}
	}
	return peers
}
func checkRegions(ctx context.Context, home string, pins []string) (string, string) {
	list, err := regions(ctx)
	if err != nil {
		return "地图读取失败", "地图不可用"
	}
	if len(pins) == 0 {
		if home == "" {
			return "未选定中继", ""
		}
		pins = []string{home}
	}
	pins = pins[:min(len(pins), 5)]
	results := make([]string, len(pins))
	issues := make([]string, len(pins))
	var wg sync.WaitGroup
	for i, code := range pins {
		wg.Go(func() {
			for _, r := range list {
				if r.Code != code {
					continue
				}
				value, ok := regionTCP(ctx, r, nil)
				results[i] = code + " · " + value
				if !ok {
					issues[i] = code
				}
				return
			}
			results[i] = code + " · 未找到"
			issues[i] = code
		})
	}
	wg.Wait()
	failed := slices.DeleteFunc(issues, func(s string) bool { return s == "" })
	reason := ""
	if len(failed) > 0 {
		reason = "中继异常 " + strings.Join(failed, ", ")
	}
	return strings.Join(results, " / "), reason
}
func checkTunnel(ctx context.Context, last []peerResult, cfg settings) tunnelReport {
	s, err := readTunnel(ctx)
	if err != nil {
		return tunnelReport{State: err.Error(), Degraded: true}
	}
	if s.BackendState != "Running" {
		return tunnelReport{State: "未连接", Degraded: true}
	}
	peers := monitoredPeers(s, last, cfg.PinnedPeers)
	r := tunnelReport{Peers: make([]peerResult, len(peers))}
	var wg sync.WaitGroup
	wg.Go(func() { r.Relays, r.Issue = checkRegions(ctx, s.Self.Relay, cfg.PinnedRegions) })
	for i, p := range peers {
		wg.Go(func() {
			if !p.Online {
				r.Peers[i] = peerResult{Name: deviceInfo(p).Name, Path: "离线", peerID: p.ID}
				return
			}
			r.Peers[i] = probePeer(ctx, p)
			r.Peers[i].peerID = p.ID
		})
	}
	wg.Wait()
	count := 0
	var failures []string
	for i, p := range r.Peers {
		if p.OK {
			count++
		} else {
			failures = append(failures, fmt.Sprintf("设备 %d %s", i+1, p.Path))
		}
	}
	r.State = fmt.Sprintf("%d/%d 台可达", count, len(peers))
	if len(peers) == 0 {
		r.State = "运行中 · 无近期在线设备"
	}
	if len(cfg.PinnedPeers) > len(peers) {
		failures = append(failures, "收藏设备不在当前网络")
	}
	if len(failures) > 0 {
		r.Issue = strings.TrimSpace(r.Issue + " " + strings.Join(failures, "、"))
	}
	r.Failed = len(peers) >= 2 && count == 0 && !slices.ContainsFunc(r.Peers, func(p peerResult) bool { return !p.timedOut })
	r.Degraded = r.Issue != ""
	return r
}
