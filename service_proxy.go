package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/egoist/mygo/netproxy"
)

type serviceProxy struct {
	Mode, Host string
	Port       int
}

func (p serviceProxy) validate() error {
	switch p.Mode {
	case "", "system":
		if p.Host == "" && p.Port == 0 {
			return nil
		}
	case "http", "socks5":
		if p.Port < 1 || p.Port > 65535 {
			return errors.New("代理端口需在 1–65535 之间")
		}
		if ip := net.ParseIP(p.Host); ip != nil {
			if !ip.IsUnspecified() && !ip.IsMulticast() {
				return nil
			}
		} else if p.Host == "localhost" || domain(p.Host) {
			return nil
		}
		return errors.New("请填写代理 IP 或域名，不含协议、端口或账号")
	}
	return errors.New("代理配置无效")
}

func proxyWiFi(n network) bool {
	return n.WiFi.Device != "" && n.WiFi.IP != "" && n.Default == n.WiFi.Device
}

func (p serviceProxy) endpoint(target *url.URL) *url.URL {
	switch p.Mode {
	case "system":
		return netproxy.System(target)
	case "http", "socks5":
		return &url.URL{Scheme: p.Mode, Host: net.JoinHostPort(p.Host, strconv.Itoa(p.Port))}
	}
	return nil
}

func (p serviceProxy) request(ctx context.Context, l link, t Target) result {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+t.Address+"/", nil)
	if err != nil {
		return result{Problem: "目标地址无效"}
	}
	proxy := p.endpoint(req.URL)
	if proxy == nil {
		return result{Problem: "未匹配系统代理"}
	}
	if ctx.Err() != nil || route("default") != l.Device {
		return result{Problem: "检测已暂停"}
	}
	req.Header.Set("User-Agent", "LinkWatch/0.3 (macOS; connectivity check)")
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, MaxResponseHeaderBytes: 65536}
	start := time.Now()
	resp, err := tr.RoundTrip(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(err, &cert) {
			return result{Problem: "证书异常", Unsafe: true}
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return result{Problem: "代理访问超时"}
		}
		return result{Problem: "代理访问失败"}
	}
	defer resp.Body.Close()
	return classifyWebResponse(result{MS: elapsed(start)}, resp, t.Address)
}
