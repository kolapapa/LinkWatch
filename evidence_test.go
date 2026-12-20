package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestScopedDNSRetry(t *testing.T) {
	servers := dnsByDevice(`DNS configuration (for scoped queries)
resolver #1
 nameserver[0] : 192.168.1.1
 nameserver[1] : 192.168.1.1
 nameserver[2] : 114.114.114.114
 if_index : 1 (w0)
resolver #2
 nameserver[0] : 192.168.2.1
 if_index : 2 (w1)`)
	if servers["w0"] != "192.168.1.1, 114.114.114.114" {
		t.Fatal(servers)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, fail := range []error{context.DeadlineExceeded, errNoAddress, errBind} {
		calls := 0
		ips, n, err := resolveScoped(ctx, link{Device: "w0"}, servers["w0"], "example.org", func(part context.Context, l link, s, host string) ([]string, error) {
			calls++
			if l.Device != "w0" || host != "example.org" {
				t.Fatal(l, host)
			}
			if calls == 1 {
				d, _ := part.Deadline()
				if time.Until(d) > time.Second/2 || s != "192.168.1.1" {
					t.Fatal(s, d)
				}
				return nil, fail
			}
			if s != "114.114.114.114" {
				t.Fatal(s)
			}
			return []string{"1.2.3.4"}, nil
		})
		if fail == context.DeadlineExceeded {
			if n != 2 || err != nil || len(ips) != 1 {
				t.Fatal(n, err, ips)
			}
		} else if n != 1 || err != fail {
			t.Fatal(n, err)
		}
	}
}
func TestWebAddressRetry(t *testing.T) {
	for _, first := range []result{{Problem: "TCP 连接失败"}, {Problem: "证书异常", Unsafe: true}, {Problem: "HTTP 501", Code: 501}, {Code: 403}} {
		r := tryWeb(t.Context(), []string{"a", "b", "c"}, func(_ context.Context, ip string) result {
			if ip == "a" {
				return first
			}
			return result{Code: 200}
		})
		if first.Code != 0 || first.Unsafe {
			if r.AddressTry != 1 || r.Code != first.Code || r.Unsafe != first.Unsafe {
				t.Fatal(r)
			}
		} else if r.AddressTry != 2 || r.Code != 200 {
			t.Fatal(r)
		}
	}
}
func TestSharedDNSFailure(t *testing.T) {
	l := link{Device: "w0", IP: "10.0.0.1", DNS: "10.0.0.2"}
	p := defaults()
	for _, tc := range []struct {
		name   string
		change string
		fail   error
		want   string
	}{
		{"verified", "", nil, unknown}, {"timeout", "", errors.New("timeout"), down}, {"binding", "", errBind, unknown}, {"certificate", "", &tls.CertificateVerificationError{}, unknown}, {"expired", "time", nil, down}, {"different interface", "device", nil, down}, {"different DNS", "dns", nil, down},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refs := make(references)
			seed := check{At: 100, Results: []result{{Site: "www.qq.com", Protocol: "HTTPS", verifiedIP: "1.2.3.4"}}}
			refs.checkDNS(t.Context(), l, &seed, nil)
			c := check{State: down, At: 101}
			for _, target := range p.Targets[:3] {
				c.Results = append(c.Results, result{Protocol: "HTTPS", Site: target.Address, Problem: "DNS 失败"})
			}
			c.Results = append(c.Results, result{Aux: true, Protocol: "DNS", Site: "www.baidu.com @ 114.114.114.114", DNS: 5})
			line := l
			switch tc.change {
			case "time":
				c.At = 1001
			case "device":
				line.Device = "other"
			case "dns":
				line.DNS = "10.0.0.3"
			}
			refs.checkDNS(t.Context(), line, &c, func(_ context.Context, _ link, site, ip string) error {
				if tc.change != "" || ip != "1.2.3.4" || site != "www.qq.com" {
					t.Error(site, ip)
				}
				return tc.fail
			})
			if c.State != tc.want || p.classifyRound(primaryResults(c.Results)) != tc.want || p.passes(c, 1) {
				t.Fatal(c)
			}
			f := diagnose(c)
			if f.Resolution != "0/3 通过" || f.Control != "1/1 通过" || f.Web != "未检测" {
				t.Fatal(f)
			}
			if tc.name == "verified" {
				if !strings.Contains(f.Title, "TLS") || p.decide(streak{Failed: 1}, false, c, mockCheck(3), "", true).Move != "" || p.decide(streak{Recovered: 1}, true, c, mockCheck(3), "", true).Move != "" {
					t.Fatal(c, f)
				}
			}
			b, _ := json.Marshal(seed)
			if strings.Contains(string(b), "1.2.3.4") {
				t.Fatal("retained address on disk")
			}
		})
	}
}
