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
	"time"
)

const week = 7 * 24 * time.Hour

type settings struct {
	Monitor, Auto, Notify, Standby bool
	AutoUpdate                     bool
	AllowSplitVPN, AllowLocalProxy bool
	Backup                         string `json:",omitempty"`
	// Aliases maps macOS network service names to names shown in LinkWatch.
	Aliases map[string]string `json:",omitempty"`
	// Icons maps service names to the illustration picked for them.
	Icons map[string]string `json:",omitempty"`
	Rules
}
type record struct {
	At                        int64
	Interval                  int `json:",omitempty"`
	Kind, Route, Action, Note string
	WiFi, USB                 check
}
type archive struct {
	dir  string
	rows []record
	day  string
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
	return nil
}
func (a *archive) clear() error {
	files, e := filepath.Glob(filepath.Join(a.dir, "log-????-??-??.jsonl"))
	if e != nil {
		return e
	}
	for _, path := range files {
		if e = os.Remove(path); e != nil {
			return e
		}
	}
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
