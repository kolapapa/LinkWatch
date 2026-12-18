package main

import (
	"strings"
	"testing"
)

const splitVPN = `* (Connected)  service VPN (io.tailscale.ipn.macsys) "Tailscale"`
const localProxy = `HTTPEnable : 1
HTTPProxy : 127.0.0.1
SOCKSProxy : localhost`

func TestVPNPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, vpn, proxy, def, redirect string
		strictVPN, strictProxy, blocked bool
	}{
		{"tailnet and proxy", splitVPN, localProxy, "w0", "", false, false, false},
		{"after takeover", splitVPN, localProxy, "u0", "", false, false, false},
		{"strict VPN", splitVPN, localProxy, "w0", "", true, false, true},
		{"strict proxy", splitVPN, localProxy, "w0", "", false, true, true},
		{"split tunnel", "* (Connected)  VPN (other)", "", "w0", "", false, false, false},
		{"VPN starting", "* (Connecting)  VPN (other)", "", "w0", "", false, false, true},
		{"VPN stopping", "* (Disconnecting)  VPN (other)", "", "w0", "", false, false, true},
		{"exit node", splitVPN, "", "utun4", "", false, false, true},
		{"TUN lower half", "", localProxy, "w0", "1.1.1.1", false, false, true},
		{"TUN upper half", splitVPN, localProxy, "w0", "223.5.5.5", false, false, true},
		{"TUN IPv6", splitVPN, localProxy, "w0", "2606:4700:4700::1111", false, false, true},
		{"PAC", "", "ProxyAutoConfigEnable : 1", "w0", "", false, false, true},
		{"remote proxy", "", "HTTPProxy : remote.example.org", "w0", "", false, false, true},
		{"missing public route", "", "", "w0", "missing", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, _ := fixture(t)
			n.WiFi.Gateway = "10.0.0.1"
			n.USB.Gateway = "192.168.77.1"
			n.Default = tc.def
			n.Guard = n.assess(tc.vpn, tc.proxy, func(ip string) string {
				if tc.redirect == ip {
					return "utun4"
				}
				if tc.redirect == "missing" || strings.Contains(ip, ":") {
					return ""
				}
				return tc.def
			})
			got := n.protected(settings{AllowSplitVPN: !tc.strictVPN, AllowLocalProxy: !tc.strictProxy})
			if (got.Guard != "") != tc.blocked {
				t.Fatalf("guard %q", got.Guard)
			}
			if tc.vpn == splitVPN && got.VPN != "Tailscale" {
				t.Fatal(got.VPN)
			}
		})
	}
}
func TestVPNChangeDuringProbe(t *testing.T) {
	n, sw := fixture(t)
	old := *n
	n.VPN = "Tailscale"
	if sw.take(old) == nil || sw.held != nil || n.Default != "w0" {
		t.Fatal("VPN appeared mid-probe")
	}
}
func TestSplitVPNFailoverAndRestore(t *testing.T) {
	e, n, w, _ := scenario(t)
	n.VPN = "Tailscale"
	n.LocalProxy = true
	e.sw.current = func() network { return n.protected(e.cfg) }
	e.cycle(false)
	e.cycle(false)
	if !e.state().Owned || n.Default != "u0" || n.VPN != "Tailscale" || !n.LocalProxy {
		t.Fatal(e.state())
	}
	if e.configure("allowSplitVPN", 0) == nil {
		t.Fatal("edited protections during takeover")
	}
	*w = good
	e.cycle(false)
	e.cycle(false)
	if e.state().Owned || n.Default != "w0" || n.VPN != "Tailscale" || !n.LocalProxy {
		t.Fatal(e.state())
	}
	if err := e.configure("allowSplitVPN", 0); err != nil || e.state().Net.Guard == "" {
		t.Fatal(err, e.state())
	}
}
