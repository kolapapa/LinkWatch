package main

import (
	"context"
	"errors"
	"net/netip"
	"time"
)

func validateEndpoint(target string) error {
	if target == "" {
		return nil
	}
	addr, err := netip.ParseAddrPort(target)
	if err != nil || !unicast(addr.Addr()) || addr.Port() == 0 || addr.String() != target || netip.MustParsePrefix("100.64.0.0/10").Contains(addr.Addr()) {
		return errors.New("关键服务请填写公网 IPv4:端口，留空关闭")
	}
	return nil
}

func probeTCP(l link, target string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := bound(ctx, l, "tcp4", target)
	if errors.Is(err, errBind) {
		return unknown
	}
	if err != nil {
		return down
	}
	conn.Close()
	return good
}

func (e *engine) checkTCP(c *check, l link) {
	if e.cfg.CriticalTCP == "" || l.IP == "" {
		return
	}
	c.TCPTarget = e.cfg.CriticalTCP
	c.TCPState = e.tcp(l, c.TCPTarget, time.Duration(e.cfg.Timeout)*time.Second)
}

func (p Rules) hasTCPHistory(w, u check, verified bool) bool {
	if p.CriticalTCP == "" || w.State == absent {
		return true
	}
	if w.TCPTarget != p.CriticalTCP || w.TCPState == "" {
		return false
	}
	return w.TCPState != down || u.State == absent || verified && u.TCPTarget == p.CriticalTCP && u.TCPState != ""
}

func (p Rules) effectiveWiFi(w, u check) check {
	if (w.State == good || w.State == partial) && p.backupAdvantage(w, u) {
		w.State = down
	}
	return w
}

func (p Rules) backupAdvantage(w, u check) bool {
	return p.CriticalTCP != "" && w.TCPTarget == p.CriticalTCP && u.TCPTarget == p.CriticalTCP && w.TCPState == down && u.TCPState == good && p.passes(u, p.BackupVotes)
}

func tcpSummary(w, u check) string {
	label := func(state string) string {
		switch state {
		case good:
			return "可达"
		case down:
			return "不可达"
		default:
			return "未确认"
		}
	}
	text := "关键 TCP · Wi-Fi " + label(w.TCPState)
	if u.TCPState != "" {
		text += " / 备用 " + label(u.TCPState)
	}
	return text
}
