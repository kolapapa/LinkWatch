package main

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

const setup = "/usr/sbin/networksetup"

type service struct{ Name, Port, Device string }
type link struct{ Name, Device, IP, Gateway, DNS string }
type network struct {
	Order []service `json:"-"`
	// USB is the backup link, whatever its medium. Stored history uses this key.
	WiFi, USB      link
	Default, Guard string
	VPN            string
	LocalProxy     bool
	// Label is the user's alias for the backup service, if any.
	Label string `json:",omitempty"`
	// Kind names the backup line's illustration: the user's pick, else Guess.
	Kind, Guess string `json:",omitempty"`
}

// kinds are the backup device illustrations the page can draw.
var kinds = []string{"f50pro", "f50", "u60pro", "v50", "phone", "dongle", "cpe"}

// guessKind picks an illustration from a macOS service name.
func guessKind(name string) string {
	s := strings.ToLower(name)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
	}
	switch {
	case has("iphone", "ipad", "android", "pixel", "phone"):
		return "phone"
	case has("u60"):
		return "u60pro"
	case has("v50"):
		return "v50"
	case has("f50 pro", "f50pro", "u30 pro"):
		return "f50pro"
	case has("f50"):
		return "f50"
	case has("cpe", "5g router"):
		return "cpe"
	case has("ethernet", "lan", "10/100", "thunderbolt", "ax88", "rtl81"):
		return "dongle"
	}
	return "f50pro"
}

// describe fills in the backup line's alias and illustration from settings.
func (n network) describe(c settings) network {
	n.Label = c.Aliases[n.USB.Name]
	n.Kind, n.Guess = c.Icons[n.USB.Name], ""
	if n.USB.Name != "" {
		n.Guess = guessKind(n.USB.Name)
	}
	if n.Kind == "" {
		n.Kind = n.Guess
	}
	return n
}

// backupLabel names the backup line for people: the alias, else the macOS service name.
func (n network) backupLabel() string {
	if n.Label != "" {
		return n.Label
	}
	return n.USB.Name
}

func tool(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, args...)
	c.Env = []string{"LANG=C", "LC_ALL=C", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	out, err := c.Output()
	return strings.TrimSpace(string(out)), err
}

var header = regexp.MustCompile(`^\(([0-9]+|\*)\) (.+)$`)
var hardware = regexp.MustCompile(`^\(Hardware Port: (.*), Device: (.*)\)$`)

func parseOrder(text string) ([]service, error) {
	var all []service
	name := ""
	seen := map[string]bool{}
	for _, raw := range strings.Split(text, "\n") {
		s := strings.TrimSpace(raw)
		if s == "" || strings.HasPrefix(s, "An asterisk ") {
			continue
		}
		if h := header.FindStringSubmatch(s); h != nil && name == "" {
			name = h[2]
			continue
		}
		h := hardware.FindStringSubmatch(s)
		if h == nil || name == "" || seen[name] || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "*") {
			return nil, fmt.Errorf("网络服务列表格式异常，未改动设置")
		}
		seen[name] = true
		all = append(all, service{name, h[1], h[2]})
		name = ""
	}
	if name != "" || len(all) == 0 {
		return nil, fmt.Errorf("网络服务列表不完整")
	}
	return all, nil
}
func readOrder() ([]service, error) {
	s, e := tool(setup, "-listnetworkserviceorder")
	if e != nil {
		return nil, e
	}
	return parseOrder(s)
}
func route(target string) string {
	args := []string{"-n", "get"}
	if strings.Contains(target, ":") {
		args = append(args, "-inet6")
	}
	out, err := tool("/sbin/route", append(args, target)...)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "interface" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func dnsByDevice(text string) map[string]string {
	out := map[string]string{}
	_, body, ok := strings.Cut(text, "DNS configuration (for scoped queries)")
	if !ok {
		return out
	}
	for _, part := range strings.Split(body, "resolver #") {
		var dev string
		var servers []string
		for _, s := range strings.Split(part, "\n") {
			k, v, _ := strings.Cut(s, " : ")
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if strings.HasPrefix(k, "nameserver[") && net.ParseIP(v).To4() != nil && !slices.Contains(servers, v) {
				servers = append(servers, v)
			}
			if k == "if_index" {
				_, d, _ := strings.Cut(v, "(")
				dev = strings.TrimSuffix(d, ")")
			}
		}
		if dev != "" && out[dev] == "" {
			out[dev] = strings.Join(servers, ", ")
		}
	}
	return out
}
func readLink(s service, dns map[string]string) link {
	dev := s.Device
	l := link{Name: s.Name, Device: dev}
	if dev == "" {
		return l
	}
	nic, e := net.InterfaceByName(dev)
	if e != nil || nic.Flags&net.FlagUp == 0 {
		return l
	}
	l.IP, _ = tool("/usr/sbin/ipconfig", "getifaddr", dev)
	if net.ParseIP(l.IP).To4() == nil {
		l.IP = ""
		return l
	}
	l.Gateway, _ = tool("/usr/sbin/ipconfig", "getoption", dev, "router")
	l.DNS = dns[dev]
	return l
}

// virtual reports services that can't carry a backup uplink: Wi-Fi itself,
// tunnels, bridges, Apple's peer-to-peer links and serial-only USB devices.
func virtual(s service) bool {
	port := strings.ToLower(s.Port)
	if s.Device == "" || s.Port == "Wi-Fi" || strings.Contains(port, "bridge") || strings.Contains(port, "vpn") {
		return true
	}
	for _, prefix := range []string{"utun", "ppp", "ipsec", "bridge", "awdl", "llw", "anpi", "gif", "stf", "lo", "usbmodem", "usbserial"} {
		if strings.HasPrefix(s.Device, prefix) {
			return true
		}
	}
	return false
}

// pickBackup returns the pinned service, or else the first service in macOS
// order that has an IPv4 address and a gateway.
func pickBackup(order []service, pin string, read func(service) link) link {
	for _, s := range order {
		if virtual(s) || pin != "" && s.Name != pin {
			continue
		}
		if l := read(s); pin != "" || l.IP != "" && l.Gateway != "" {
			return l
		}
	}
	return link{Name: pin}
}

// backups lists every service that could serve as the backup line.
func backups() ([]link, error) {
	order, err := readOrder()
	if err != nil {
		return nil, err
	}
	list := []link{}
	for _, s := range order {
		if !virtual(s) {
			list = append(list, readLink(s, nil))
		}
	}
	return list, nil
}
func inspect(cfg settings) network {
	var n network
	var err error
	n.Order, err = readOrder()
	if err != nil {
		n.Guard = "无法读取服务顺序"
		return n
	}
	dns, _ := tool("/usr/sbin/scutil", "--dns")
	resolvers := dnsByDevice(dns)
	for _, s := range n.Order {
		if s.Port == "Wi-Fi" {
			n.WiFi = readLink(s, resolvers)
			break
		}
	}
	n.USB = pickBackup(n.Order, cfg.Backup, func(s service) link { return readLink(s, resolvers) })
	n = n.describe(cfg)
	n.Default = route("default")
	vpn, vErr := tool("/usr/sbin/scutil", "--nc", "list")
	proxy, pErr := tool("/usr/sbin/scutil", "--proxy")
	if vErr != nil || pErr != nil {
		n.Guard = "无法确认 VPN 或代理状态"
		return n
	}
	n.Guard = n.assess(vpn, proxy, route)
	return n
}

// A connected network extension may only carry private routes. Check public
// destinations on both sides of /1 splits, not just the default route.
func (n *network) assess(vpn, proxy string, lookup func(string) string) string {
	for _, line := range strings.Split(vpn, "\n") {
		if strings.Contains(line, "(Connecting)") || strings.Contains(line, "(Disconnecting)") {
			return "VPN 正在连接或断开，请等待路由稳定"
		}
		if !strings.Contains(line, "(Connected)") {
			continue
		}
		if n.VPN == "" && strings.Contains(line, "(io.tailscale.ipn.") {
			n.VPN = "Tailscale"
		} else {
			n.VPN = "VPN"
		}
	}
	if strings.Contains(proxy, "ProxyAutoConfigEnable : 1") || strings.Contains(proxy, "ProxyAutoDiscoveryEnable : 1") {
		return "系统使用自动代理配置"
	}
	for _, line := range strings.Split(proxy, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), " : ")
		if !ok || !strings.HasSuffix(k, "Proxy") {
			continue
		}
		if v != "127.0.0.1" && v != "localhost" && v != "::1" {
			return "系统使用非本机代理"
		}
		n.LocalProxy = true
	}
	switch {
	case n.WiFi.IP == "" || n.WiFi.Gateway == "":
		return "Wi-Fi 未就绪，交由 macOS 选路"
	case n.USB.IP == "" && n.USB.Name != "":
		return n.backupLabel() + " 未连接"
	case n.USB.IP == "":
		return "未找到可用的备用线路"
	case n.WiFi.Gateway == n.USB.Gateway:
		return "两条链路网关冲突"
	case strings.HasPrefix(n.Default, "utun") || strings.HasPrefix(n.Default, "ppp"):
		return "VPN 或 TUN 已接管默认出口"
	case n.Default == "" || n.Default != n.WiFi.Device && n.Default != n.USB.Device:
		return "默认出口不是 Wi-Fi 或备用线路"
	}
	for _, ip := range []string{"223.5.5.5", "1.1.1.1", "2606:4700:4700::1111", "2001:4860:4860::8888"} {
		dev := lookup(ip)
		if dev == "" && strings.Contains(ip, ":") {
			continue
		}
		if dev == "" {
			return "无法确认公网路由"
		}
		if dev != n.Default {
			return "公网路由与默认出口不一致，可能由 VPN 或 TUN 接管"
		}
	}
	return ""
}

const localProxyGuard = "检测到本机代理，未允许代理下切换"

func (n network) protected(cfg settings) network {
	if n.Guard != "" {
		return n
	}
	switch {
	case n.VPN != "" && !cfg.AllowSplitVPN:
		n.Guard = n.VPN + " 已连接，未允许分流 VPN 下切换"
	case n.LocalProxy && !cfg.AllowLocalProxy:
		n.Guard = localProxyGuard
	}
	return n
}
func (n network) sameEnvironment(other network) bool {
	return n.WiFi == other.WiFi && n.USB == other.USB && n.Default == other.Default && n.Guard == other.Guard && n.VPN == other.VPN && n.LocalProxy == other.LocalProxy && slices.Equal(n.Order, other.Order)
}
func promotion(n network) ([]service, error) {
	if n.Guard != "" || n.Default != n.WiFi.Device || n.USB.IP == "" || n.WiFi.IP == "" {
		return nil, fmt.Errorf("当前网络不满足接管条件")
	}
	wi, usb := -1, -1
	for i, s := range n.Order {
		if s.Device == n.WiFi.Device && s.Port == "Wi-Fi" {
			wi = i
		}
		if s.Device == n.USB.Device && s.Name == n.USB.Name {
			usb = i
		}
	}
	if wi < 0 || usb <= wi {
		return nil, fmt.Errorf("无法安全调整优先级")
	}
	for _, s := range n.Order[wi+1 : usb] {
		if s.Device == "" {
			return nil, fmt.Errorf("存在未识别的网络服务")
		}
		if routable(s.Device) {
			return nil, fmt.Errorf("其他活动网络位于两项服务之间")
		}
	}
	next := slices.Clone(n.Order)
	copy(next[wi+1:usb+1], next[wi:usb])
	next[wi] = n.Order[usb]
	return next, nil
}

// routable reports an interface that is up with an IPv4 address that isn't
// link-local. IPv6 link-local addresses alone can't take over the default route.
func routable(dev string) bool {
	nic, e := net.InterfaceByName(dev)
	if e != nil || nic.Flags&net.FlagUp == 0 {
		return false
	}
	addrs, e := nic.Addrs()
	if e != nil {
		return true
	}
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil && !ip.IP.IsLinkLocalUnicast() {
			return true
		}
	}
	return false
}
func reorder(before, after []service) error {
	current, err := readOrder()
	if err != nil || !slices.Equal(current, before) {
		return fmt.Errorf("服务顺序已变化，放弃写入")
	}
	args := []string{"-ordernetworkservices"}
	for _, s := range after {
		args = append(args, s.Name)
	}
	// The order read back from macOS is authoritative, even on an ambiguous command result.
	_, _ = tool(setup, args...)
	got, e := readOrder()
	if e != nil || !slices.Equal(got, after) {
		return fmt.Errorf("macOS 未应用新顺序，请检查管理员权限和网络设置")
	}
	return nil
}
