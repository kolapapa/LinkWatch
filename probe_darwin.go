package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/sys/unix"
)

const (
	good    = "ok"
	partial = "partial"
	down    = "down"
	unknown = "unknown"
	absent  = "absent"
)

type result struct {
	TCPus               int64 `json:",omitempty"`
	TLSus               int64 `json:",omitempty"`
	WaitUs              int64 `json:",omitempty"`
	diagnosticIP        string
	Site, Protocol      string
	DNS, Ping, MS, Code int
	Problem             string
	Unsafe              bool
	Aux                 bool `json:",omitempty"`
	Resolver            int  `json:",omitempty"`
	AddressTry          int  `json:",omitempty"`
	TLSProof            bool `json:",omitempty"`
	verifiedIP          string
	browserChallenge    bool
}
type check struct {
	TCPTarget   string `json:",omitempty"`
	TCPState    string `json:",omitempty"`
	State       string
	Results     []result
	Diagnostics string
	At          int64
}

func (c check) latency() int {
	sum, n := 0, 0
	for _, r := range c.Results {
		if !r.Aux && r.Problem == "" {
			sum += r.MS
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / n
}
func primaryResults(results []result) []result {
	var primary []result
	for _, r := range results {
		if !r.Aux {
			primary = append(primary, r)
		}
	}
	return primary
}
func successes(results []result) int {
	n := 0
	for _, r := range results {
		if r.Problem == "" {
			n++
		}
	}
	return n
}
func classify(results []result) string { return Rules{}.classifyRound(results) }
func (p Rules) classifyRound(results []result) string {
	if len(results) == 0 {
		return unknown
	}
	for _, r := range results {
		if r.Unsafe || r.TLSProof {
			return unknown
		}
	}
	n := successes(results)
	if n <= p.MaxPass {
		// A server rejecting HEAD isn't evidence that the link is down.
		for _, r := range results {
			if r.Problem != "" && r.Code != 0 {
				return unknown
			}
		}
		return down
	}
	if n == len(results) || n >= 2 {
		return good
	}
	return partial
}

var errBind = errors.New("网卡绑定失败")

func bound(ctx context.Context, l link, proto, addr string) (net.Conn, error) {
	nic, err := net.InterfaceByName(l.Device)
	ip := net.ParseIP(l.IP).To4()
	if err != nil || ip == nil {
		return nil, errBind
	}
	d := net.Dialer{Control: func(_, _ string, raw syscall.RawConn) error {
		var op error
		if raw.Control(func(fd uintptr) { op = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, nic.Index) }) != nil || op != nil {
			return errBind
		}
		return nil
	}}
	switch proto {
	case "tcp4":
		d.LocalAddr = &net.TCPAddr{IP: ip}
	case "udp4":
		d.LocalAddr = &net.UDPAddr{IP: ip}
	default:
		return nil, errBind
	}
	conn, err := d.DialContext(ctx, proto, addr)
	if errors.Is(err, unix.EADDRNOTAVAIL) || errors.Is(err, unix.ENXIO) {
		return nil, errBind
	}
	if err == nil {
		if until, ok := ctx.Deadline(); ok {
			conn.SetDeadline(until)
		}
	}
	return conn, err
}
func lookupOne(ctx context.Context, l link, server, host string) ([]string, error) {
	if net.ParseIP(server).To4() == nil {
		return nil, errBind
	}
	var id [2]byte
	rand.Read(id[:])
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return nil, errBind
	}
	q := dnsmessage.Question{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
	m := dnsmessage.Message{Header: dnsmessage.Header{ID: binary.BigEndian.Uint16(id[:]), RecursionDesired: true}, Questions: []dnsmessage.Question{q}}
	buf, err := m.Pack()
	if err != nil {
		return nil, errBind
	}
	c, err := bound(ctx, l, "udp4", server+":53")
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err = c.Write(buf); err != nil {
		return nil, err
	}
	data := make([]byte, 4096)
	n, err := c.Read(data)
	if err != nil {
		return nil, err
	}
	var answer dnsmessage.Message
	if answer.Unpack(data[:n]) != nil || answer.ID != m.ID || !answer.Response || len(answer.Questions) != 1 || answer.Questions[0] != q {
		return nil, errBind
	}
	if answer.RCode == dnsmessage.RCodeNameError {
		return nil, errNoAddress
	}
	if answer.RCode != dnsmessage.RCodeSuccess || answer.Truncated {
		return nil, errors.New("DNS 响应异常")
	}
	var ips []string
	for _, a := range answer.Answers {
		if body, ok := a.Body.(*dnsmessage.AResource); ok {
			ip := netip.AddrFrom4(body.A)
			if !unicast(ip) {
				return nil, errBind
			}
			if !slices.Contains(ips, ip.String()) {
				ips = append(ips, ip.String())
			}
		}
	}
	if len(ips) == 0 {
		return nil, errNoAddress
	}
	return ips, nil
}
func elapsed(t time.Time) int { return max(1, int(time.Since(t).Milliseconds())) }
func request(ctx context.Context, l link, t Target) result {
	r := result{Site: t.Address, Protocol: t.Protocol, Aux: t.Mode == "diag"}
	start := time.Now()
	host, _, _ := strings.Cut(t.Address, "/")
	ip := host
	ips := []string{host}
	server := l.DNS
	if t.Protocol == "DNS" && t.Server != "" {
		server = t.Server
		r.Site += " @ " + server
	}
	if t.Protocol == "ICMP" && host == "gateway" {
		ip = l.Gateway
		r.Site = "当前网关"
	} else if !publicIP(host) {
		var err error
		ips, r.Resolver, err = resolveScoped(ctx, l, server, host, lookupOne)
		if err != nil {
			r.Problem = "DNS 失败"
			if errors.Is(err, errNoAddress) {
				r.Unsafe = true
				r.Problem = "DNS 无地址"
			}
			if errors.Is(err, errBind) {
				r.Unsafe = true
				r.Problem = "DNS 未就绪或地址异常"
			}
			return r
		}
		ip = ips[0]
		r.DNS = elapsed(start)
	}
	switch t.Protocol {
	case "DNS":
		if r.Aux && t.Server != "" && publicIP(ip) {
			r.diagnosticIP = ip
		}
		r.MS = r.DNS
		return r
	case "ICMP":
		ms, err := ping(ctx, l, ip)
		r.Ping = ms
		r.MS = ms
		if err != nil {
			r.Unsafe = true
			r.Problem = "Ping 绑定失败"
		} else if ms == 0 {
			r.Problem = "Ping 无响应"
		}
		return r
	}
	return tryWeb(ctx, ips, func(part context.Context, ip string) result { return webRequest(part, l, t, r, host, ip, start) })
}
func webRequest(ctx context.Context, l link, t Target, r result, host, ip string, start time.Time) result {
	port := ":443"
	if t.Protocol == "HTTP" {
		port = ":80"
	}
	// Dial the scoped DNS result without replacing the Host header or TLS name.
	var tcpUS atomic.Int64
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 65536, DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
		t := time.Now()
		conn, err := bound(ctx, l, "tcp4", ip+port)
		if err == nil {
			tcpUS.Store(max(1, time.Since(t).Microseconds()))
		}
		return conn, err
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, strings.ToLower(t.Protocol)+"://"+t.Address, nil)
	if err != nil {
		r.Unsafe = true
		r.Problem = "目标地址无效"
		return r
	}
	req.Header.Set("User-Agent", "LinkWatch/0.3 (macOS; connectivity check)")
	var phase atomic.Int32
	var tlsStart, tlsUS, written, waitUS atomic.Int64
	mark := func() int64 { return time.Since(start).Microseconds() + 1 }
	finish := func(t0, duration *atomic.Int64) {
		if t := t0.Load(); t > 0 {
			duration.Store(max(1, mark()-t))
		}
	}
	trace := &httptrace.ClientTrace{
		TLSHandshakeStart: func() { phase.Store(1); tlsStart.Store(mark()) },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				finish(&tlsStart, &tlsUS)
			}
		},
		GotConn: func(httptrace.GotConnInfo) { phase.Store(2) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				written.Store(mark())
			}
		},
		GotFirstResponseByte: func() { finish(&written, &waitUS) },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	resp, err := tr.RoundTrip(req)
	r.TCPus, r.TLSus, r.WaitUs = tcpUS.Load(), tlsUS.Load(), waitUS.Load()
	if err != nil {
		var cert *tls.CertificateVerificationError
		switch {
		case errors.Is(err, errBind):
			r.Unsafe = true
			r.Problem = "绑定失败"
		case errors.As(err, &cert):
			r.Unsafe = true
			r.Problem = "证书异常"
		default:
			r.Problem = [...]string{"TCP 连接失败", "TLS 握手失败", "HTTP 响应失败"}[phase.Load()]
		}
		return r
	}
	defer resp.Body.Close()
	r.MS = elapsed(start)
	r = classifyWebResponse(r, resp, host)
	if resp.TLS != nil && !r.Unsafe && r.Problem == "" {
		r.verifiedIP = ip
	}
	return r
}

func classifyWebResponse(r result, resp *http.Response, host string) result {
	r.Code = resp.StatusCode
	r.browserChallenge = strings.EqualFold(resp.Header.Get("Cf-Mitigated"), "challenge")
	switch {
	case r.Code >= 200 && r.Code < 300 || r.Code == 403:
	case r.Code >= 300 && r.Code < 400:
		dst, e := resp.Location()
		site := strings.TrimPrefix(strings.ToLower(host), "www.")
		if e != nil || dst.Scheme != "https" || !(strings.EqualFold(dst.Hostname(), site) || strings.HasSuffix(strings.ToLower(dst.Hostname()), "."+site)) {
			r.Problem = "疑似认证跳转"
			r.Unsafe = true
		}
	default:
		r.Problem = fmt.Sprintf("HTTP %d", r.Code)
	}
	return r
}
func ping(ctx context.Context, l link, address string) (int, error) {
	nic, e := net.InterfaceByName(l.Device)
	dst := net.ParseIP(address).To4()
	if e != nil || dst == nil || net.ParseIP(l.IP).To4() == nil {
		return 0, errBind
	}
	fd, e := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, unix.IPPROTO_ICMP)
	if e != nil {
		return 0, errBind
	}
	defer unix.Close(fd)
	if unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_BOUND_IF, nic.Index) != nil {
		return 0, errBind
	}
	src := &unix.SockaddrInet4{}
	copy(src.Addr[:], net.ParseIP(l.IP).To4())
	if unix.Bind(fd, src) != nil {
		return 0, errBind
	}
	target := &unix.SockaddrInet4{}
	copy(target.Addr[:], dst)
	token := make([]byte, 12)
	rand.Read(token)
	m := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: int(binary.BigEndian.Uint16(token)), Seq: 1, Data: token}}
	b, _ := m.Marshal(nil)
	deadline, _ := ctx.Deadline()
	remaining := time.Until(deadline)
	if remaining < time.Millisecond {
		return 0, nil
	}
	tv := unix.NsecToTimeval(remaining.Nanoseconds())
	if unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv) != nil {
		return 0, errBind
	}
	start := time.Now()
	if unix.Sendto(fd, b, 0, target) != nil {
		return 0, nil
	}
	buf := make([]byte, 512)
	size, from, e := unix.Recvfrom(fd, buf, 0)
	peer, ok := from.(*unix.SockaddrInet4)
	if e != nil || !ok || peer.Addr != target.Addr || size < 20 || buf[size-20] != 0 || string(buf[size-12:size]) != string(token) {
		return 0, nil
	}
	return elapsed(start), nil
}
func probe(l link, rotate int, full, manual bool, p Rules) check {
	return measureTargets(l, rotate, full, manual, p, request)
}
func measureTargets(l link, rotate int, full, manual bool, p Rules, run func(context.Context, link, Target) result) check {
	c := check{At: time.Now().Unix()}
	if l.IP == "" {
		c.State = absent
		return c
	}
	var primary, extra []Target
	for _, t := range p.Targets {
		switch t.Mode {
		case "vote":
			primary = append(primary, t)
		case "diag":
			extra = append(extra, t)
		}
	}
	if len(primary) == 0 {
		c.State = unknown
		return c
	}
	batch := func(list []Target) []result {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Timeout)*time.Second)
		defer cancel()
		out := make([]result, len(list))
		var g sync.WaitGroup
		for i, t := range list {
			g.Go(func() { out[i] = run(ctx, l, t) })
		}
		g.Wait()
		return out
	}
	if !manual && !full && !p.fullRound() {
		i := rotate % len(primary)
		small := batch(primary[i : i+1])
		if small[0].Problem == "" && !small[0].Unsafe {
			c.State = good
			c.Results = small
			return c
		}
	}
	c.Results = batch(primary)
	c.State = p.classifyRound(c.Results)
	if manual || c.State != good {
		c.Results = append(c.Results, batch(extra)...)
	}
	return c
}
