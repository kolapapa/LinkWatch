package main

import (
	"context"
	"crypto/tls"
	"errors"
	"strings"
	"sync"
	"time"
)

var errNoAddress = errors.New("DNS 无地址")

func attemptBudget(ctx context.Context, left int) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && left > 1 {
		return context.WithTimeout(ctx, time.Until(deadline)/time.Duration(left))
	}
	return context.WithCancel(ctx)
}

func resolveScoped(ctx context.Context, l link, servers, host string, query func(context.Context, link, string, string) ([]string, error)) ([]string, int, error) {
	list := strings.Split(servers, ", ")
	var err error
	for i, s := range list {
		part, cancel := attemptBudget(ctx, len(list)-i)
		var ips []string
		ips, err = query(part, l, s, host)
		cancel()
		if err == nil || errors.Is(err, errBind) || errors.Is(err, errNoAddress) || ctx.Err() != nil {
			return ips, i + 1, err
		}
	}
	return nil, len(list), err
}

func tryWeb(ctx context.Context, ips []string, run func(context.Context, string) result) result {
	var r result
	n := min(2, len(ips))
	for i, ip := range ips[:n] {
		part, cancel := attemptBudget(ctx, n-i)
		r = run(part, ip)
		cancel()
		r.AddressTry = i + 1
		if r.Problem == "" || r.Unsafe || r.Code != 0 || ctx.Err() != nil {
			break
		}
	}
	return r
}

func webDNSFailure(items []result) bool {
	if len(items) == 0 {
		return false
	}
	for _, r := range items {
		if (r.Protocol != "HTTPS" && r.Protocol != "HTTP") || r.Problem != "DNS 失败" || r.Unsafe {
			return false
		}
	}
	return true
}

type tlsReference struct {
	ip string
	at int64
}
type referenceKey struct {
	line link
	site string
}
type references map[referenceKey]tlsReference

func verifyTLS(ctx context.Context, l link, site, ip string) error {
	c, err := bound(ctx, l, "tcp4", ip+":443")
	if err != nil {
		return err
	}
	defer c.Close()
	host, _, _ := strings.Cut(site, "/")
	return tls.Client(c, &tls.Config{ServerName: host}).HandshakeContext(ctx)
}

// Only a fresh handshake on the same link can contradict a DNS-only failure.
// Never use the saved address as a successful vote or renew it on a recheck.
func (refs references) checkDNS(ctx context.Context, l link, c *check, verify func(context.Context, link, string, string) error) {
	for k, v := range refs {
		if c.At < v.at || c.At-v.at > 900 || (k.line.Device == l.Device && k.line != l) {
			delete(refs, k)
		}
	}
	primary := primaryResults(c.Results)
	for _, r := range primary {
		if r.verifiedIP != "" && r.Protocol == "HTTPS" && !r.Unsafe && r.Problem == "" {
			refs[referenceKey{l, r.Site}] = tlsReference{r.verifiedIP, c.At}
		}
	}
	if !webDNSFailure(primary) {
		return
	}
	c.Diagnostics = "主检测均在网卡 DNS 阶段失败，网页请求尚未发出。"
	type proof struct {
		index int
		ip    string
		err   error
	}
	var probes []proof
	independent := false
	for i, r := range c.Results {
		if r.Aux || r.Protocol != "HTTPS" {
			continue
		}
		ref := refs[referenceKey{l, r.Site}]
		if ref.ip != "" {
			probes = append(probes, proof{index: i, ip: ref.ip})
		}
		host, _, _ := strings.Cut(r.Site, "/")
		for _, aux := range c.Results {
			name, _, _ := strings.Cut(aux.Site, " @ ")
			if aux.Aux && aux.Protocol == "DNS" && !aux.Unsafe && aux.Problem == "" && name == host && aux.diagnosticIP != "" && aux.diagnosticIP != ref.ip {
				independent = true
				probes = append(probes, proof{index: i, ip: aux.diagnosticIP})
				break
			}
		}
	}
	var g sync.WaitGroup
	for i, p := range probes {
		g.Go(func() { probes[i].err = verify(ctx, l, c.Results[p.index].Site, p.ip) })
	}
	g.Wait()
	for _, p := range probes {
		var cert *tls.CertificateVerificationError
		switch {
		case p.err == nil:
			c.Results[p.index].TLSProof = true
		case errors.Is(p.err, errBind), errors.As(p.err, &cert):
			c.Results[p.index].Unsafe = true
		default:
			continue
		}
		c.State = unknown
	}
	if independent {
		c.Diagnostics += "已用独立 DNS 返回的地址复核 TLS。"
	}
	if c.State == unknown {
		c.Diagnostics += "复核存在可达或不确定证据，本轮不判整线故障。"
	} else if len(probes) == 0 {
		c.Diagnostics += "无近期地址可复核，按主检测门槛判断。"
	} else {
		c.Diagnostics += "可用地址 TLS 复核未通过。"
	}
}

func (refs references) measure(l link, rotate int, full, manual bool, p Rules) check {
	c := probe(l, rotate, full, manual, p)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Timeout)*time.Second)
	defer cancel()
	refs.checkDNS(ctx, l, &c, verifyTLS)
	return c
}
