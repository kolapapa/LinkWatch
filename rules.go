package main

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
)

type Rules struct {
	Interval, Retry, Failures, BackupVotes            int
	RecoveryInterval, Recoveries, RecoveryVotes       int
	MaxPass, FailWindow, RecoveryWindow, BackupRounds int
	Timeout                                           int
	Full                                              bool
	CriticalTCP                                       string
	Targets                                           []Target
}

func defaults() Rules {
	return Rules{Interval: 60, Retry: 30, Failures: 2, BackupVotes: 2, RecoveryInterval: 30, Recoveries: 2, RecoveryVotes: 2, BackupRounds: 1, Timeout: 3, Targets: defaultTargets()}
}
func (p Rules) validate() error {
	if err := validateEndpoint(p.CriticalTCP); err != nil {
		return err
	}
	if err := p.validateTargets(); err != nil {
		return err
	}
	if !slices.Contains([]int{60, 120, 300}, p.Interval) || !slices.Contains([]int{15, 30, 60}, p.Retry) || !slices.Contains([]int{30, 60, 120}, p.RecoveryInterval) || p.Timeout < 1 || p.Timeout > 8 {
		return errors.New("检测间隔或超时超出范围")
	}
	n := p.voters()
	if p.MaxPass < 0 || p.MaxPass >= n || p.BackupVotes <= p.MaxPass || p.RecoveryVotes <= p.MaxPass || p.BackupVotes > n || p.RecoveryVotes > n {
		return errors.New("备用和恢复的达标数必须高于故障上限，且不能超过参与判断的数量")
	}
	valid := func(hits, window int) bool {
		return hits >= 1 && hits <= 10 && (window == 0 || window >= hits && window <= 10)
	}
	if !valid(p.Failures, p.FailWindow) || !valid(p.Recoveries, p.RecoveryWindow) || p.BackupRounds < 1 || p.BackupRounds > 5 {
		return errors.New("故障与恢复需 1–10 轮，命中数不可超过窗口；备用验证需 1–5 轮")
	}
	return nil
}

type streak struct {
	Failed, Recovered, Verified int
	FailMask, RecoveryMask      uint
}

// A zero window means consecutive hits. The newest sample must also qualify.
func countRound(hit bool, count int, mask uint, needed, window int) (int, uint) {
	if window == 0 {
		if !hit {
			return 0, 0
		}
		return min(count+1, needed), 0
	}
	mask = (mask << 1) & ((1 << window) - 1)
	if hit {
		mask |= 1
	}
	return bits.OnesCount(mask), mask
}
func (s streak) failures(p Rules, w check) (int, uint) {
	return countRound(w.State == down, s.Failed, s.FailMask, p.Failures, p.FailWindow)
}
func (s streak) needBackup(p Rules, owned bool, w check) bool {
	n, _ := s.failures(p, w)
	return !owned && w.State == down && n >= p.Failures
}
func (p Rules) passes(c check, required int) bool {
	if c.State != good && c.State != partial {
		return false
	}
	primary := primaryResults(c.Results)
	if len(primary) != p.voters() || classify(primary) == unknown {
		return false
	}
	return successes(primary) >= required
}
func roundText(hits, window int) string {
	if window == 0 {
		return fmt.Sprintf("连续 %d 轮", hits)
	}
	return fmt.Sprintf("近 %d 轮中至少 %d 轮", window, hits)
}
func (p Rules) summary() string {
	return fmt.Sprintf("%d 项 · 巡检 %d 秒 · 故障 ≤%d，%s / %d 秒 · 备用 ≥%d × %d 轮 · 恢复 ≥%d，%s / %d 秒", p.voters(), p.Interval, p.MaxPass, roundText(p.Failures, p.FailWindow), p.Retry, p.BackupVotes, p.BackupRounds, p.RecoveryVotes, roundText(p.Recoveries, p.RecoveryWindow), p.RecoveryInterval)
}

type verdict struct {
	Path         []string
	Move, Reason string
	Delay        int
	Counts       streak
}

// Both the scheduler and the preview call this function. It performs no probes or writes.
func (p Rules) decide(s streak, owned bool, w, u check, guard string, auto bool) verdict {
	d := p.decideLines(s, owned, p.effectiveWiFi(w, u), u, guard, auto)
	if d.Move != "" && p.CriticalTCP != "" {
		d.Delay = min(d.Delay, p.Retry)
	}
	if p.CriticalTCP != "" && w.TCPState != "" {
		if !owned && w.TCPState == down && w.State == good {
			d.Delay = min(d.Delay, p.Retry)
			if u.TCPState == good && !p.passes(u, p.BackupVotes) {
				d.Reason = "备用常规检测未达标，保留 Wi-Fi 并复查"
			} else if u.TCPState == down {
				d.Reason = "两线均不可达，按常规检测保留 Wi-Fi"
			}
		}
		d.Reason = tcpSummary(w, u) + " · " + d.Reason
	}
	return d
}

func (p Rules) decideLines(s streak, owned bool, w, u check, guard string, auto bool) verdict {
	d := verdict{Delay: p.Retry}
	if owned {
		d.Delay = p.RecoveryInterval
		d.Path = []string{"usb", "recover", "usb"}
		if guard != "" || u.State == absent || w.State == absent {
			d.Move = "restore"
			d.Path = []string{"usb", "release"}
			d.Delay = p.Retry
			d.Reason = "网络环境改变，结束接管"
			if guard != "" {
				d.Reason += " · " + guard
			}
			return d
		}
		hit := p.passes(w, p.RecoveryVotes)
		if w.State != unknown && w.State != "" {
			d.Counts.Recovered, d.Counts.RecoveryMask = countRound(hit, s.Recovered, s.RecoveryMask, p.Recoveries, p.RecoveryWindow)
		}
		if hit && d.Counts.Recovered >= p.Recoveries {
			d.Move = "restore"
			d.Delay = p.Interval
			d.Path = []string{"usb", "recover", "release", "wifi"}
			d.Reason = "Wi-Fi " + roundText(p.Recoveries, p.RecoveryWindow) + "达标，切回 Wi-Fi"
			d.Counts = streak{}
			return d
		}
		d.Reason = fmt.Sprintf("保持备用线路 · Wi-Fi 恢复 %d/%d 轮", d.Counts.Recovered, p.Recoveries)
		if !hit && p.RecoveryWindow > 0 {
			d.Reason += " · 本轮未达标"
		}
		if u.State != good {
			d.Reason += " · 备用也异常"
		}
		return d
	}
	switch w.State {
	case absent:
		d.Reason = "Wi-Fi 未连接 · 由 macOS 选路"
		d.Path = []string{"probe", "hold"}
		return d
	case down, good, partial:
		d.Counts.Failed, d.Counts.FailMask = s.failures(p, w)
	default:
		d.Reason = "探测结果不确定 · 清空轮次，暂不切换"
		d.Path = []string{"probe", "hold"}
		return d
	}
	if w.State == good {
		d.Path = []string{"probe", "wifi"}
		d.Reason = "Wi-Fi 可用"
		d.Delay = p.Interval
		return d
	}
	if w.State == partial {
		d.Path = []string{"probe", "fail", "hold"}
		d.Reason = "部分可达 · 本轮未达到故障条件"
		return d
	}
	if d.Counts.Failed < p.Failures {
		d.Path = []string{"probe", "fail", "hold"}
		d.Reason = fmt.Sprintf("Wi-Fi 故障 %d/%d 轮 · 等待复查", d.Counts.Failed, p.Failures)
		return d
	}
	d.Path = []string{"probe", "fail", "verify", "hold"}
	switch {
	case guard != "":
		d.Reason = guard
	case !p.passes(u, p.BackupVotes):
		d.Reason = fmt.Sprintf("备用未达到 %d/%d 项 · 不切换", p.BackupVotes, p.voters())
	case s.Verified+1 < p.BackupRounds:
		d.Counts.Verified = s.Verified + 1
		d.Reason = fmt.Sprintf("备用验证 %d/%d 轮 · 继续复查", d.Counts.Verified, p.BackupRounds)
	case !auto:
		d.Counts.Verified = p.BackupRounds - 1
		d.Reason = "仅观察 · 满足切至备用线路的条件"
	default:
		d.Move = "take"
		d.Reason = "Wi-Fi " + roundText(p.Failures, p.FailWindow) + "异常，备用验证通过"
		d.Path[3] = "usb"
		d.Delay = p.RecoveryInterval
		d.Counts = streak{}
	}
	return d
}

// Only repeated takeovers delay the next promotion. Restoring the user's order is always allowed.
type switchHistory struct {
	takes []int64
	until int64
}

func (h *switchHistory) track(now int64, move string) {
	switch move {
	case "take":
		h.takes = append(h.takes, now)
		if len(h.takes) > 3 {
			h.takes = h.takes[1:]
		}
	case "restore":
		if len(h.takes) == 3 && now-h.takes[0] < 30*60 {
			h.until = now + 180
		}
	}
}

func (h switchHistory) guard(now int64, owned bool, guard string) string {
	if !owned && guard == "" && now < h.until {
		return fmt.Sprintf("频繁切换保护 · %d 秒后可重新接管", h.until-now)
	}
	return guard
}

type Trial struct {
	WiFi, USB int
	VPN       bool
}
type frame struct {
	Decision verdict
	At       int
	Owned    bool
}

func (p Rules) mockCheck(n int) check {
	if n == -2 {
		return check{State: absent}
	}
	if n == -1 {
		return check{State: unknown}
	}
	r := make([]result, p.voters())
	for i := n; i < len(r); i++ {
		r[i].Problem = "超时"
	}
	return check{State: p.classifyRound(r), Results: r}
}
func (*Desk) Simulate(p Rules, inputs []Trial) ([]frame, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	if len(inputs) < 1 || len(inputs) > 32 {
		return nil, errors.New("推演支持 1–32 轮")
	}
	var s streak
	var flaps switchHistory
	var frames []frame
	owned := false
	elapsed := 0
	n := p.voters()
	for i, t := range inputs {
		if t.WiFi < -2 || t.WiFi > n || t.USB < -2 || t.USB > n {
			return nil, errors.New("模拟可达数超出范围")
		}
		if i > 0 {
			prev := inputs[i-1]
			if prev.VPN != t.VPN || (prev.USB == -2) != (t.USB == -2) || (prev.WiFi == -2) != (t.WiFi == -2) {
				s = streak{}
			}
		}
		guard := ""
		if t.VPN {
			guard = "VPN 接管公网，仅观察"
		} else if t.USB == -2 {
			guard = "备用线路未连接"
		}
		guard = flaps.guard(int64(elapsed), owned, guard)
		d := p.decide(s, owned, p.mockCheck(t.WiFi), p.mockCheck(t.USB), guard, true)
		flaps.track(int64(elapsed), d.Move)
		if d.Move != "" {
			owned = d.Move == "take"
		}
		s = d.Counts
		frames = append(frames, frame{d, elapsed, owned})
		elapsed += d.Delay
	}
	return frames, nil
}
