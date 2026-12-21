package main

import (
	"context"
	"testing"
	"time"
)

func TestUpdatePreference(t *testing.T) {
	dir := t.TempDir()
	e, err := newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !e.cfg.AutoUpdate {
		t.Fatal("expected automatic updates")
	}
	e.streak.Failed = 1
	v := e.state()
	v.Next = 123
	v.LastAt = 120
	e.publish(v)
	if err := e.configure("autoUpdate", 0); err != nil {
		t.Fatal(err)
	}
	if e.streak.Failed != 1 || e.state().Next != 123 || e.state().LastAt != 120 || e.timer != nil || len(e.history.rows) != 0 {
		t.Fatal("updating this preference disturbed the monitoring schedule")
	}
	e, err = newEngine(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e.cfg.AutoUpdate || !e.cfg.Monitor {
		t.Fatal(e.cfg)
	}
}

func TestDownloadProgress(t *testing.T) {
	for _, step := range []struct {
		n, total int64
		message  string
	}{
		{0, 0, "正在下载 v1.2.3"},
		{63, 100, "正在下载 v1.2.3"},
		{100, 100, "正在验证 v1.2.3"},
		{1, 500, "正在下载 v1.2.3"},
	} {
		v := downloadState("1.2.3", step.n, step.total)
		if v.Phase != "busy" || v.Message != step.message || v.Version != "1.2.3" || v.Downloaded != step.n || v.Total != step.total {
			t.Fatal(v)
		}
	}
}

func TestUpdateGuards(t *testing.T) {
	s := snapshot{Config: settings{AutoUpdate: true, Monitor: true}, Net: network{Default: "en0", WiFi: link{Device: "en0"}, USB: link{Device: "en8"}}, WiFi: check{State: good}}
	if !canDownload(s, true) {
		t.Fatal("healthy main line blocked")
	}
	for _, test := range []struct {
		name   string
		change func(*snapshot)
		manual bool
	}{
		{"disabled", func(v *snapshot) { v.Config.AutoUpdate = false }, true},
		{"paused", func(v *snapshot) { v.Config.Monitor = false }, true},
		{"unhealthy", func(v *snapshot) { v.WiFi.State = down }, true},
		{"takeover", func(v *snapshot) { v.Owned = true }, false},
		{"manual backup", func(v *snapshot) { v.Net.Default = "en8" }, false},
		{"offline", func(v *snapshot) { v.Net.Default = "" }, false},
		{"vpn", func(v *snapshot) { v.Net.Default = "utun0" }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := s
			test.change(&v)
			if canDownload(v, true) || canDownload(v, false) != test.manual {
				t.Fatal("unexpected policy")
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			u := Updates{automatic: true, cancel: cancel}
			u.networkChanged(v)
			if ctx.Err() == nil {
				t.Fatal("transfer was not canceled")
			}
		})
	}
}
