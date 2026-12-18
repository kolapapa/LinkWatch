package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func mockCheck(n int) check { return defaults().mockCheck(n) }
func TestDecision(t *testing.T) {
	var st streak
	for _, a := range []struct {
		state string
		owned bool
		want  string
	}{
		{down, false, "wait"}, {partial, false, "wait"}, {down, false, "wait"}, {unknown, false, "wait"}, {down, false, "wait"}, {down, false, "verify"},
		{good, true, "wait"}, {down, true, "wait"}, {good, true, "wait"}, {good, true, "restore"},
	} {
		p := defaults()
		w := check{State: a.state}
		if w.State == good {
			w = mockCheck(3)
		}
		d := p.decide(st, a.owned, w, mockCheck(3), "", true)
		got := "wait"
		if st.needBackup(p, a.owned, w) {
			got = "verify"
		} else if d.Move == "restore" {
			got = "restore"
		}
		st = d.Counts
		if got != a.want {
			t.Fatalf("%v got %s", a, got)
		}
	}
	ok := result{Code: 403}
	bad := result{Problem: "timeout"}
	unsafe := result{Problem: "certificate", Unsafe: true}
	for _, c := range []struct {
		r    []result
		want string
	}{{[]result{ok, ok, bad}, good}, {[]result{ok, bad, bad}, partial}, {[]result{bad, bad, bad}, down}, {[]result{ok, ok, unsafe}, unknown}, {nil, unknown}} {
		if classify(c.r) != c.want {
			t.Fatal(c)
		}
	}
}
func TestReadNetwork(t *testing.T) {
	text := `An asterisk (*) denotes that a network service is disabled.
(1) Main Wi-Fi
(Hardware Port: Wi-Fi, Device: en0)
(2) F50
(Hardware Port: F50, Device: en7)
(3) U30 Pro OpenWrt ncm + serial
(Hardware Port: U30 Pro OpenWrt ncm + serial, Device: en8)
(4) Tailscale
(Hardware Port: io.tailscale.ipn.macsys, Device: )`
	list, err := parseOrder(text)
	if err != nil || len(list) != 4 || list[3].Device != "" || virtual(list[2]) || !virtual(list[3]) {
		t.Fatal(list, err)
	}
	if _, err = parseOrder(text + "\n(5) Missing"); err == nil {
		t.Fatal("incomplete order accepted")
	}
	dns := dnsByDevice("DNS configuration (for scoped queries)\nresolver #1\n nameserver[0] : 192.168.77.1\n if_index : 32 (en8)\nresolver #2\n nameserver[0] : 192.168.1.1\n if_index : 14 (en0)")
	if dns["en8"] != "192.168.77.1" || dns["en0"] != "192.168.1.1" {
		t.Fatal(dns)
	}
}
func fixture(t *testing.T) (*network, *switcher) {
	n := &network{WiFi: link{Device: "w0", IP: "10.0.0.5"}, USB: link{Name: "stick", Device: "u0", IP: "192.168.77.2"}, Default: "w0", Order: []service{{"main", "Wi-Fi", "w0"}, {"stick", "U30 Pro OpenWrt", "u0"}, {"lan", "Ethernet", "eth0"}}}
	s := &switcher{dir: t.TempDir(), current: func() network { return *n }, apply: func(before, after []service) error {
		if !slices.Equal(n.Order, before) {
			return errors.New("conflict")
		}
		n.Order = after
		n.Default = after[0].Device
		return nil
	}}
	return n, s
}
func TestSwitchRecovery(t *testing.T) {
	n, s := fixture(t)
	origin := n.Order
	n.Guard = "VPN"
	if s.take(*n) == nil {
		t.Fatal("VPN unguarded")
	}
	n.Guard = ""
	if err := s.take(*n); err != nil || n.Default != "u0" {
		t.Fatal(err)
	}
	s.held = nil
	if err := s.recover(); err != nil || n.Default != "w0" || !slices.Equal(origin, n.Order) {
		t.Fatal(err)
	}
	if err := s.take(*n); err != nil {
		t.Fatal(err)
	}
	n.Order = slices.Clone(n.Order)
	n.Order[2].Name = "edited"
	if s.restore() == nil || n.Order[2].Name != "edited" || s.held != nil {
		t.Fatal("overwrote manual changes")
	}
}
func TestRefusedWrite(t *testing.T) {
	n, s := fixture(t)
	s.apply = func([]service, []service) error { return errors.New("refused") }
	if s.take(*n) == nil || s.held != nil || n.Default != "w0" {
		t.Fatal("failed write left a lease")
	}
	if _, err := os.Stat(s.path()); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestArchive(t *testing.T) {
	a := archive{dir: t.TempDir()}
	now := time.Now()
	for _, days := range []int{9, 2, 0} {
		if e := a.append(record{At: now.AddDate(0, 0, -days).Unix(), Kind: "巡检", Note: "=A1"}); e != nil {
			t.Fatal(e)
		}
	}
	f, _ := os.OpenFile(a.path(now), os.O_APPEND|os.O_WRONLY, 0600)
	f.WriteString("incomplete")
	f.Close()
	b := archive{dir: a.dir}
	if err := b.load(now); err != nil || len(b.rows) != 2 {
		t.Fatal(err, b.rows)
	}
	var out bytes.Buffer
	if err := writeCSV(&out, b.rows); err != nil || !bytes.Contains(out.Bytes(), []byte("'=A1")) {
		t.Fatal(err)
	}
	if err := b.clear(); err != nil || len(b.rows) != 0 {
		t.Fatal(err)
	}
}
func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	e, err := newEngine(dir)
	if err != nil || e.cfg.Auto || !e.cfg.Monitor {
		t.Fatal(err)
	}
	if err = e.configure("monitor", 0); err != nil {
		t.Fatal(err)
	}
	invalid := defaults()
	invalid.Interval = 5
	if err = e.saveRules(invalid, defaults(), false); err == nil {
		t.Fatal("tiny interval")
	}
	e.shutdown()
	restored, err := newEngine(dir)
	if err != nil || restored.cfg.Monitor {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "restore.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestLiveReadOnly(t *testing.T) {
	if os.Getenv("LINKWATCH_LIVE") != "1" {
		t.Skip()
	}
	n := inspect(settings{})
	t.Log(n.Default, n.Guard, n.WiFi.Device, n.USB.Device)
	for _, l := range []link{n.WiFi, n.USB} {
		if l.IP == "" || l.DNS == "" {
			t.Fatalf("link not found %s", l.Device)
		}
		c := probe(l, 0, true, true, defaults())
		t.Log(l.Device, c)
		if c.State != good {
			t.Errorf("unexpected state: %s", c.State)
		}
	}
}
