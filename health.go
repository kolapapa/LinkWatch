package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

type roundTrace struct {
	Before, After, Guard, Move      string
	Auto, VPN, Proxy, Owned, Failed bool
	Voters                          int
	Path                            []string `json:",omitempty"`
}

func lineRole(n network) string {
	switch n.Default {
	case "":
		return "无出口"
	case n.WiFi.Device:
		return "Wi-Fi"
	case n.USB.Device:
		return "备用"
	default:
		return "其他接口"
	}
}

type finding struct {
	Title, Advice, Gateway, DNS, Web string
	Resolution, Control, Transport   string
	Passed, Tested, Latency          int
}

func tested(passed, total int) string {
	if total == 0 {
		return "未检测"
	}
	return fmt.Sprintf("%d/%d 通过", passed, total)
}

// Explain what this sample supports. Diagnostic probes never count as votes.
func diagnose(c check) finding {
	primary := primaryResults(c.Results)
	f := finding{Tested: len(primary), Passed: successes(primary), Latency: c.latency(), Gateway: "未检测"}
	var dnsOK, dnsTotal, webOK, webTotal int
	var mainOK, mainDNS, controlOK, controlDNS, fallback, alt, blocked, tcpFail, tlsFail, replyFail, denied int
	var proof bool
	var portal, cert, unsafe bool
	for _, r := range c.Results {
		if !r.Aux {
			proof = proof || r.TLSProof
			if r.Resolver > 1 && r.DNS > 0 {
				fallback++
			}
			if r.AddressTry > 1 && r.Problem == "" {
				alt++
			}
			if r.Code == 403 {
				denied++
			}
			switch r.Problem {
			case "TCP 连接失败":
				tcpFail++
			case "TLS 握手失败":
				tlsFail++
			case "HTTP 响应失败":
				replyFail++
			}
			if r.Protocol == "HTTP" || r.Protocol == "HTTPS" {
				if strings.HasPrefix(r.Problem, "DNS ") {
					blocked++
					mainDNS++
				} else if r.DNS > 0 {
					mainDNS++
					mainOK++
				}
			}
		} else if r.Protocol == "DNS" && strings.Contains(r.Site, " @ ") {
			controlDNS++
			if r.Problem == "" {
				controlOK++
			}
		}
		if r.Protocol == "ICMP" && r.Site == "当前网关" {
			f.Gateway = "未响应"
			if r.Unsafe {
				f.Gateway = "无法检测"
			} else if r.Problem == "" {
				f.Gateway = fmt.Sprintf("%d ms", r.MS)
			}
		}
		if r.Protocol == "DNS" || r.DNS > 0 || strings.HasPrefix(r.Problem, "DNS ") {
			dnsTotal++
			if r.DNS > 0 || r.Protocol == "DNS" && r.Problem == "" {
				dnsOK++
			}
		}
		if (r.Protocol == "HTTP" || r.Protocol == "HTTPS") && !strings.HasPrefix(r.Problem, "DNS ") {
			webTotal++
			if r.Problem == "" {
				webOK++
			}
		}
		portal = portal || r.Problem == "疑似认证跳转"
		cert = cert || r.Problem == "证书异常"
		unsafe = unsafe || r.Unsafe && !r.Aux
	}
	f.DNS, f.Web = tested(dnsOK, dnsTotal), tested(webOK, webTotal)
	f.Resolution = tested(mainOK, mainDNS)
	f.Control = tested(controlOK, controlDNS)
	f.Transport = ""
	for _, part := range []struct {
		n    int
		name string
	}{{blocked, "未发网页请求"}, {tcpFail, "TCP 失败"}, {tlsFail, "TLS 失败"}, {replyFail, "响应失败"}, {denied, "403 受限"}, {fallback, "次选 DNS 成功"}, {alt, "第二地址成功"}} {
		if part.n > 0 {
			if f.Transport != "" {
				f.Transport += " · "
			}
			f.Transport += fmt.Sprintf("%s %d 项", part.name, part.n)
		}
	}
	switch {
	case c.State == absent:
		f.Title, f.Advice = "线路未就绪", "检查设备连接与 IPv4 地址分配。"
	case len(c.Results) == 0:
		f.Title, f.Advice = "暂无探测证据", "执行一次完整体检，或检查检测目标。"
	case portal:
		f.Title, f.Advice = "可能需要网络认证", "检查是否有登录页面。确认网络可信后再认证。"
	case cert:
		f.Title, f.Advice = "证书验证异常", "核对系统时间和证书，避免跳过验证。"
	case unsafe:
		f.Title, f.Advice = "检测条件异常", "检查网卡绑定、DNS 地址和检测目标，本轮结果不确定。"
	case proof:
		f.Title, f.Advice = "解析异常，TLS 仍可达", "近期地址通过了同网卡证书复核。检查该线路 DNS，复核不计为恢复。"
	case webDNSFailure(primary) && controlOK > 0:
		f.Title, f.Advice = "网卡 DNS 失败，对照可解析", "网页请求尚未发出。检查该网卡的 DNS 设置，对照解析成功不能证明网页可用。"
	case webDNSFailure(primary):
		f.Title, f.Advice = "域名解析未成功", "主检测均停在 DNS，尚未验证网页。检查网卡解析器和上游连接。"
	case dnsTotal > 0 && dnsOK == 0:
		f.Title, f.Advice = "域名解析未成功", "核对网卡 DNS 与网关。上游中断也会导致解析失败。"
	case webTotal > 0 && webOK == 0 && dnsOK > 0:
		f.Title, f.Advice = "网页探测未成功", "部分域名解析成功，请核对站点响应和出口限制。"
	case c.State == down && f.Gateway == "未响应":
		f.Title, f.Advice = "网关与公网探测异常", "先核对本地链路。网关也可能禁用了 Ping。"
	case c.State == down:
		f.Title, f.Advice = "公网可达性异常", "检查上游连接和检测目标，比较另一条线路的结果。"
	case c.State == unknown:
		f.Title, f.Advice = "本轮无法确认", "检查各目标的错误详情后重新体检。"
	case f.Passed < f.Tested || c.State == partial:
		f.Title, f.Advice = "部分目标异常", "用另一条线路对比失败目标，排查站点或路径问题。"
	case fallback+alt > 0:
		f.Title, f.Advice = "重试后可达", "部分首选解析器或站点地址未成功，已在同一网卡内重试。"
	case denied > 0:
		f.Title, f.Advice = "可达，服务访问受限", "403 表示服务器已应答，不保证实际业务可用。"
	case dnsOK < dnsTotal || webOK < webTotal:
		f.Title, f.Advice = "辅助检测有异常", "主检测通过，请查看未通过的诊断项。"
	default:
		f.Title, f.Advice = "主检测通过", "所测目标均可达。网卡直连结果不代表代理和应用的实际体验。"
	}
	return f
}

type exam struct {
	At        int64
	WiFi, USB finding
	Trace     *roundTrace
}
type incident struct {
	Start, End, Previous int64
	Title, Status        string
	Rounds, Takes        int
}
type healthReport struct {
	Week   weeklyReport
	Exam   *exam
	Events []incident
	Days   calendar
}

func tookOver(r record) bool { return r.Action == "切至备用线路" || r.Action == "切至 F50 Pro" }

// Only a subsequent good scheduled sample can confirm recovery. Never bridge a sleep gap.
func analyze(rows []record, now int64) healthReport {
	var report healthReport
	var open *incident
	var prev, lastExam *record
	for i := range rows {
		r := &rows[i]
		if r.Kind == "手动" {
			lastExam = r
			continue
		}
		if r.Kind != "巡检" {
			continue
		}
		if prev != nil && (r.At-prev.At > int64(max(1, prev.Interval)+65) || r.At < prev.At) {
			if open != nil {
				open.Status = "采样中断"
				open = nil
			}
			prev = nil
		}
		if r.WiFi.State == unknown || r.WiFi.State == "" {
			if open != nil {
				open.Status = "结果不确定"
				open = nil
			}
			prev = nil
			continue
		}
		serviceDown := r.WiFi.TCPState == down
		if open == nil && (serviceDown || r.WiFi.State != good || r.Action == "切换保护") {
			title := diagnose(r.WiFi).Title
			if serviceDown && r.WiFi.State == good {
				title = "关键 TCP 服务不可达"
			}
			report.Events = append(report.Events, incident{Start: r.At, Title: title, Status: "待确认"})
			open = &report.Events[len(report.Events)-1]
			if prev != nil {
				open.Previous = prev.At
			}
		}
		if open != nil {
			open.End = r.At
			open.Rounds++
			if tookOver(*r) {
				open.Takes++
			}
			switch {
			case r.Action == "切换保护":
				open.Status = "切换受阻"
				open = nil
			case !serviceDown && r.WiFi.TCPState != unknown && r.WiFi.State == good && (r.Trace == nil || !r.Trace.Owned):
				open.Status = "已恢复"
				open = nil
			}
		}
		prev = r
	}
	if open != nil && now-prev.At > int64(max(1, prev.Interval)+65) {
		open.Status = "采样中断"
	}
	if lastExam != nil {
		report.Exam = &exam{lastExam.At, diagnose(lastExam.WiFi), diagnose(lastExam.USB), lastExam.Trace}
	}
	slices.Reverse(report.Events)
	return report
}

func (d *Desk) Health() healthReport {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	now := time.Now()
	rows := e.history.since(now.Add(-week).Unix())
	report := analyze(rows, now.Unix())
	report.Week = summarizeWeek(rows, report.Events, e.usage.Sessions, now)
	report.Days = maps.Clone(e.history.days)
	return report
}
