package main

import (
	"slices"
	"testing"
)

// The order below mirrors a real Mac: serial gadgets, an unplugged modem,
// a tethered router, a bridge and a VPN.
var desk = []service{
	{"Wi-Fi", "Wi-Fi", "en0"},
	{"ESP32", "ESP32", "usbmodem2101"},
	{"F50", "F50", "en7"},
	{"Router", "U30 Pro OpenWrt ncm + serial", "en8"},
	{"iPhone USB", "iPhone USB", "en9"},
	{"Thunderbolt Bridge", "Thunderbolt Bridge", "bridge0"},
	{"Tailscale", "io.tailscale.ipn.macsys", ""},
	{"Work VPN", "VPN (Cisco)", "utun3"},
}

func reader(up ...string) func(service) link {
	return func(s service) link {
		l := link{Name: s.Name, Device: s.Device}
		if slices.Contains(up, s.Device) {
			l.IP, l.Gateway = "172.20.10.2", "172.20.10.1"
		}
		return l
	}
}

func TestPickBackup(t *testing.T) {
	for _, c := range []struct {
		pin  string
		up   []string
		want string
		ip   bool
	}{
		{"", []string{"en8", "en9"}, "Router", true},
		{"", []string{"en9"}, "iPhone USB", true},
		{"", []string{"en0", "bridge0", "utun3"}, "", false},
		{"", nil, "", false},
		{"iPhone USB", []string{"en8", "en9"}, "iPhone USB", true},
		{"iPhone USB", []string{"en8"}, "iPhone USB", false},
		{"Gone", []string{"en8"}, "Gone", false},
	} {
		got := pickBackup(desk, c.pin, reader(c.up...))
		if got.Name != c.want || (got.IP != "") != c.ip {
			t.Errorf("pin %q up %v: got %+v", c.pin, c.up, got)
		}
	}
	for _, s := range desk {
		if virtual(s) != slices.Contains([]string{"Wi-Fi", "ESP32", "Thunderbolt Bridge", "Tailscale", "Work VPN"}, s.Name) {
			t.Error(s)
		}
	}
}

func TestLeaseForAnyBackup(t *testing.T) {
	order := desk[:5]
	for i, s := range order[1:] {
		after := append([]service{s, order[0]}, slices.Delete(slices.Clone(order[1:]), i, i+1)...)
		if (lease{order, after}).valid() == virtual(s) {
			t.Fatal(s, after)
		}
	}
	bad := [][]service{
		order,
		{order[3], order[1], order[0], order[2], order[4]},
		{desk[5], desk[0], desk[1], desk[2], desk[3], desk[4]},
	}
	for _, after := range bad {
		before := order
		if len(after) == 6 {
			before = append(slices.Clone(order[:5]), desk[5])
		}
		if (lease{before, after}).valid() {
			t.Fatal("accepted", after)
		}
	}
	twoWiFi := []service{{"a", "Wi-Fi", "en0"}, {"b", "Wi-Fi", "en1"}, {"c", "USB", "en8"}}
	if (lease{twoWiFi, []service{twoWiFi[2], twoWiFi[0], twoWiFi[1]}}).valid() {
		t.Fatal("ambiguous Wi-Fi")
	}
}

func TestBackupChoiceSaved(t *testing.T) {
	e, _, _, _ := scenario(t)
	if e.setBackup("") != nil || e.setBackup("No Such Service") == nil {
		t.Fatal("bad pin handling")
	}
	list, err := backups()
	if err != nil || len(list) == 0 {
		t.Skip("no backup-capable services on this Mac")
	}
	e.sw.held = &lease{}
	if e.setBackup(list[0].Name) == nil {
		t.Fatal("changed backup during takeover")
	}
	e.sw.held = nil
	e.streak.Failed = 1
	if err := e.setBackup(list[0].Name); err != nil || e.streak.Failed != 0 {
		t.Fatal(err)
	}
	again, err := newEngine(e.history.dir)
	if err != nil || again.cfg.Backup != list[0].Name {
		t.Fatal(err, again.cfg)
	}
}

func TestAlias(t *testing.T) {
	e, _, _, _ := scenario(t)
	e.view.Net.Default = "u0"
	shared := e.state().Config.Aliases
	for _, bad := range []string{"一二三四五六七八九十一二三四五六七八九十一二三四五", "a\nb"} {
		if e.setAlias("stick", bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
	if e.setAlias("", "x") == nil {
		t.Fatal("named nothing")
	}
	if err := e.setAlias("stick", "  F50pro "); err != nil {
		t.Fatal(err)
	}
	v := e.state()
	if v.Net.Label != "F50pro" || v.Route != "F50pro" || shared != nil || e.cfg.alias("stick") != "F50pro" {
		t.Fatal(v.Net.Label, v.Route)
	}
	if got := (network{USB: link{Name: "stick"}, Label: "F50pro"}).backupLabel(); got != "F50pro" {
		t.Fatal(got)
	}
	again, err := newEngine(e.history.dir)
	if err != nil || again.cfg.Aliases["stick"] != "F50pro" {
		t.Fatal(err, again.cfg)
	}
	if err := e.setAlias("stick", "stick"); err != nil || e.cfg.Aliases != nil || e.state().Route != "stick" {
		t.Fatal(err, e.cfg.Aliases, e.state().Route)
	}
}
