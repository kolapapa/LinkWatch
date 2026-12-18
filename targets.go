package main

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

type Target struct {
	Protocol, Address, Server, Mode string
}

func defaultTargets() []Target {
	var list []Target
	for _, host := range []string{"www.baidu.com", "www.qq.com", "www.163.com"} {
		list = append(list, Target{Protocol: "HTTPS", Address: host, Mode: "vote"})
	}
	for _, ip := range []string{"114.114.114.114", "223.5.5.5"} {
		list = append(list, Target{Protocol: "DNS", Address: "www.baidu.com", Server: ip, Mode: "diag"})
	}
	for _, host := range []string{"gateway", "114.114.114.114", "www.baidu.com", "www.qq.com", "www.163.com"} {
		list = append(list, Target{Protocol: "ICMP", Address: host, Mode: "diag"})
	}
	return list
}

var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func domain(host string) bool {
	labels := strings.Split(host, ".")
	if len(host) > 253 || len(labels) < 2 {
		return false
	}
	for _, v := range labels {
		if !hostLabel.MatchString(v) {
			return false
		}
	}
	tld := labels[len(labels)-1]
	return strings.ContainsAny(strings.ToLower(tld), "abcdefghijklmnopqrstuvwxyz")
}
func unicast(ip netip.Addr) bool { return ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() }
func publicIP(host string) bool  { ip, err := netip.ParseAddr(host); return err == nil && unicast(ip) }
func (t Target) validate() error {
	if t.Mode != "vote" && t.Mode != "diag" && t.Mode != "off" {
		return errors.New("请选择参与判断、仅诊断或停用")
	}
	if t.Protocol != "DNS" && t.Server != "" {
		return errors.New("只有 DNS 检测可以指定解析服务器")
	}
	if len(t.Address) > 384 || strings.ContainsAny(t.Address, "?#@\\ \t\r\n") {
		return errors.New("地址不能包含凭据、空格、查询参数或片段")
	}
	switch t.Protocol {
	case "HTTP", "HTTPS":
		u, err := url.Parse("https://" + t.Address)
		if err != nil || u.Host != u.Hostname() || (!domain(u.Host) && !publicIP(u.Host)) {
			return errors.New("请填公网域名或 IPv4，可附路径，不填协议和端口")
		}
	case "DNS":
		if !domain(t.Address) {
			return errors.New("DNS 需要填写查询域名")
		}
		if t.Server != "" && !publicIP(t.Server) {
			return errors.New("DNS 服务器请填公网 IPv4，留空使用当前网卡 DNS")
		}
	case "ICMP":
		if t.Address == "gateway" && t.Mode != "vote" {
			return nil
		}
		if !domain(t.Address) && !publicIP(t.Address) {
			return errors.New("Ping 需要公网 IPv4 或域名，gateway 仅用于诊断")
		}
	default:
		return errors.New("不支持该协议")
	}
	return nil
}
func (p Rules) voters() int {
	n := 0
	for _, t := range p.Targets {
		if t.Mode == "vote" {
			n++
		}
	}
	return n
}
func (p Rules) validateTargets() error {
	if len(p.Targets) > 16 {
		return errors.New("最多配置 16 条检测目标")
	}
	seen := map[string]int{}
	ping := 0
	for i, t := range p.Targets {
		if err := t.validate(); err != nil {
			return fmt.Errorf("目标 %d：%w", i+1, err)
		}
		if t.Mode == "off" {
			continue
		}
		host, path, _ := strings.Cut(t.Address, "/")
		key := t.Protocol + ":" + strings.ToLower(host) + "/" + path + "@" + t.Server
		if j := seen[key]; j != 0 {
			return fmt.Errorf("目标 %d 与目标 %d 重复", i+1, j)
		}
		seen[key] = i + 1
		if t.Mode == "vote" && t.Protocol == "ICMP" {
			ping++
		}
	}
	n := p.voters()
	if n < 1 || n > 8 {
		return errors.New("请选择 1–8 个参与判断的目标")
	}
	if n-p.MaxPass <= ping {
		return errors.New("不能仅因 Ping 丢包判定故障，请增加非 ICMP 目标或调低故障可达上限")
	}
	return nil
}
func (p Rules) fullRound() bool {
	if p.Full || p.MaxPass > 0 {
		return true
	}
	for _, t := range p.Targets {
		if t.Mode == "vote" && t.Protocol != "HTTPS" {
			return true
		}
	}
	return false
}
func (*Desk) ValidateRules(p Rules) error { return p.validate() }
