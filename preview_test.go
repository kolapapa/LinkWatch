package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewIsolation(t *testing.T) {
	support := t.TempDir()
	prod := filepath.Join(support, "LinkWatch")
	if err := os.Mkdir(prod, 0700); err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(prod, "restore.json")
	if err := os.WriteFile(snapshotPath, []byte("production"), 0600); err != nil {
		t.Fatal(err)
	}
	const name = "LinkWatch Preview"
	dir := filepath.Join(support, name)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := settings{Monitor: true, Auto: true, AutoUpdate: true, TunnelRepair: true, Rules: defaults()}
	if err := saveJSON(filepath.Join(dir, "settings.json"), cfg); err != nil {
		t.Fatal(err)
	}
	e, err := openAppEngine(support, name)
	if err != nil {
		t.Fatal(err)
	}
	s := e.state()
	if !s.Preview || !s.Config.Monitor || s.Config.Auto || s.Config.AutoUpdate || s.Config.TunnelRepair || e.sw.dir != dir || e.history.dir != dir {
		t.Fatal("preview failed to isolate settings or storage")
	}
	if e.sw.apply(nil, nil) == nil {
		t.Fatal("preview accepted a service order change")
	}
	d := Desk{app: e}
	for _, key := range []string{"auto", "autoUpdate", "login", "tunnelRepair"} {
		if err := d.Change(key, 1); err == nil {
			t.Fatalf("preview accepted %s", key)
		}
	}
	u := Updates{app: e}
	u.init()
	if u.Status().Phase != "disabled" {
		t.Fatal("preview updater is enabled")
	}
	if data, err := os.ReadFile(snapshotPath); err != nil || string(data) != "production" {
		t.Fatal("preview touched the production snapshot")
	}
}
