package main

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const week = 7 * 24 * time.Hour

const (
	themeAurora = iota
	themeSea
	themeApricot
)

type settings struct {
	PinnedPeers                    []string `json:",omitempty"`
	PinnedRegions                  []string `json:",omitempty"`
	HideTunnel                     bool     `json:",omitempty"`
	TunnelWatch, TunnelRepair      bool
	Budget                         budget
	Watch                          servicePlan
	Theme                          int
	TrayMode                       int `json:",omitempty"`
	Monitor, Auto, Notify, Standby bool
	AutoUpdate                     bool
	AllowSplitVPN, AllowLocalProxy bool
	Backup                         string `json:",omitempty"`
	// Aliases maps macOS network service names to names shown in LinkWatch.
	Aliases map[string]string `json:",omitempty"`
	// Icons maps service names to the illustration picked for them.
	Icons       map[string]string `json:",omitempty"`
	PeerIcons   map[string]string `json:",omitempty"`
	PeerAliases map[string]string `json:",omitempty"`
	Rules
}

func (e *engine) loadSettings(pending bool) error {
	path := e.configPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// Only fresh installs opt into split VPN by default.
		e.cfg.AllowSplitVPN = true
		return nil
	}
	if err != nil {
		return err
	}
	cfg := e.cfg
	// JSON decoding may overwrite slice entries before reporting a type error.
	cfg.Targets = slices.Clone(cfg.Targets)
	if json.Unmarshal(data, &cfg) != nil || strings.TrimSpace(string(data)) == "null" {
		cfg = e.cfg
		e.view.Warning = "设置文件损坏"
	} else if err := cfg.Rules.validate(); err != nil {
		cfg.Rules = defaults()
		e.view.Warning = "策略无效：" + err.Error()
	}
	if e.view.Warning != "" {
		backup, err := os.CreateTemp(e.history.dir, "settings-invalid-*.json")
		if err != nil {
			return err
		}
		_, err = backup.Write(data)
		if err = errors.Join(err, backup.Close()); err != nil {
			return err
		}
		cfg.Monitor = false
		e.view.Warning += "。已暂停监测，原文件备份为 " + filepath.Base(backup.Name())
	}
	if err := cfg.Watch.validate(); err != nil {
		cfg.Watch = servicePlan{}
		e.view.Warning = strings.TrimSpace(e.view.Warning + " 服务监控配置无效，已关闭。")
	}
	if cfg.Theme < themeAurora || cfg.Theme > themeApricot {
		cfg.Theme = themeAurora
	}
	if !cfg.Budget.valid() {
		cfg.Budget = budget{}
	}
	if cfg.TrayMode < trayIcon || cfg.TrayMode > trayBudget {
		cfg.TrayMode = trayIcon
	}
	if pending || !cfg.Monitor {
		cfg.Auto = false
	}
	e.cfg = cfg
	if pending || e.view.Warning != "" {
		return saveJSON(path, cfg)
	}
	return nil
}

type record struct {
	At                        int64
	Interval                  int         `json:",omitempty"`
	Trace                     *roundTrace `json:",omitempty"`
	Kind, Route, Action, Note string
	WiFi, USB                 check
}
type archive struct {
	dir             string
	rows            []record
	day             string
	days            calendar
	calendarWarning error
}

func (c settings) alias(name string) string {
	if a := c.Aliases[name]; a != "" {
		return a
	}
	return name
}
func readJSON(path string, v any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func saveJSON(path string, v any) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".write-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = json.NewEncoder(f).Encode(v); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (a *archive) since(cut int64) []record {
	i := len(a.rows)
	for i > 0 && a.rows[i-1].At >= cut {
		i--
	}
	return a.rows[i:]
}

func (a *archive) path(t time.Time) string {
	return filepath.Join(a.dir, "log-"+t.UTC().Format("2006-01-02")+".jsonl")
}
func (a *archive) prune(now time.Time) error {
	cutoff := now.Add(-week)
	a.rows = slices.DeleteFunc(a.rows, func(r record) bool { return r.At < cutoff.Unix() })
	files, e := filepath.Glob(filepath.Join(a.dir, "log-????-??-??.jsonl"))
	if e != nil {
		return e
	}
	for _, p := range files {
		if p < a.path(cutoff) {
			if e = os.Remove(p); e != nil {
				return e
			}
		}
	}
	return nil
}
func (a *archive) load(now time.Time) error {
	if e := a.prune(now); e != nil {
		return e
	}
	for i := 7; i >= 0; i-- {
		f, e := os.Open(a.path(now.Add(-time.Duration(i) * 24 * time.Hour)))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			var row record
			if json.Unmarshal(scan.Bytes(), &row) == nil && row.At >= now.Add(-week).Unix() {
				a.rows = append(a.rows, row)
			}
		}
		f.Close()
		if e = scan.Err(); e != nil {
			return e
		}
	}
	a.calendarWarning = a.loadCalendar(now)
	return nil
}
func (a *archive) append(row record) error {
	now := time.Unix(row.At, 0)
	path := a.path(now)
	if a.day != path {
		if e := a.prune(now); e != nil {
			return e
		}
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	// Keep a torn final record from consuming the next sample after a crash.
	if a.day != path {
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if info.Size() > 0 {
			var last [1]byte
			if _, err = f.ReadAt(last[:], info.Size()-1); err != nil {
				return err
			}
			if last[0] != '\n' {
				if _, err = f.WriteString("\n"); err != nil {
					return err
				}
			}
		}
		a.day = path
	}
	if e = json.NewEncoder(f).Encode(row); e != nil {
		return e
	}
	a.rows = append(a.rows, row)
	if a.days == nil {
		a.days = calendar{}
	}
	if key := a.days.add(row); key != "" {
		if err := a.pruneCalendar(now); err != nil {
			return err
		}
		return saveJSON(a.dayPath(key), a.days[key])
	}
	return nil
}
func (a *archive) clear() error {
	files, e := filepath.Glob(filepath.Join(a.dir, "log-????-??-??.jsonl"))
	if e != nil {
		return e
	}
	days, err := filepath.Glob(a.dayPath("????-??-??"))
	if err != nil {
		return err
	}
	for _, path := range append(files, days...) {
		if e = os.Remove(path); e != nil {
			return e
		}
	}
	a.days = calendar{}
	a.day = ""
	a.rows = nil
	return nil
}
func writeCSV(w io.Writer, rows []record) error {
	if _, e := io.WriteString(w, "\ufeff"); e != nil {
		return e
	}
	c := csv.NewWriter(w)
	c.Write([]string{"时间", "来源", "默认出口", "Wi-Fi 状态", "Wi-Fi 主检测毫秒", "备用线路状态", "备用线路毫秒", "事件", "原因"})
	for _, r := range rows {
		item := []string{time.Unix(r.At, 0).Format(time.RFC3339), r.Kind, r.Route, r.WiFi.State, strconv.Itoa(r.WiFi.latency()), r.USB.State, strconv.Itoa(r.USB.latency()), r.Action, r.Note}
		for i, s := range item {
			if len(s) > 0 && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
				item[i] = "'" + s
			}
		}
		if e := c.Write(item); e != nil {
			return fmt.Errorf("写入 CSV: %w", e)
		}
	}
	c.Flush()
	return c.Error()
}
