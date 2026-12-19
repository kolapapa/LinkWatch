package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Daily summaries contain only counts, never probe addresses or service names.
type hourStats struct {
	Good, Partial, Down, Absent, Unknown, Takes int
}

type dayStats [24]hourStats

type calendar map[string]dayStats

func (c calendar) add(r record) string {
	if r.Kind != "巡检" {
		return ""
	}
	t := time.Unix(r.At, 0)
	key := t.Format(time.DateOnly)
	day := c[key]
	h := &day[t.Hour()]
	switch r.WiFi.State {
	case good:
		h.Good++
	case partial:
		h.Partial++
	case down:
		h.Down++
	case absent:
		h.Absent++
	default:
		h.Unknown++
	}
	if tookOver(r) {
		h.Takes++
	}
	c[key] = day
	return key
}

func (a *archive) dayPath(key string) string { return filepath.Join(a.dir, "health-"+key+".json") }

func (a *archive) pruneCalendar(now time.Time) error {
	cutoff := now.AddDate(0, 0, -89).Format(time.DateOnly)
	for key := range a.days {
		if key < cutoff {
			if err := os.Remove(a.dayPath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			delete(a.days, key)
		}
	}
	return nil
}

// A crash between the JSONL append and the summary update can leave a saved day behind.
func (d dayStats) samples() int {
	total := 0
	for _, h := range d {
		total += h.Good + h.Partial + h.Down + h.Absent + h.Unknown
	}
	return total
}
func (a *archive) loadCalendar(now time.Time) error {
	a.days = calendar{}
	files, err := filepath.Glob(a.dayPath("????-??-??"))
	if err != nil {
		return err
	}
	for _, file := range files {
		key := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "health-"), ".json")
		if key < now.AddDate(0, 0, -89).Format(time.DateOnly) {
			if err := os.Remove(file); err != nil {
				return err
			}
			continue
		}
		var d dayStats
		if err := readJSON(file, &d); err == nil {
			a.days[key] = d
		}
	}
	recent := calendar{}
	for _, r := range a.rows {
		recent.add(r)
	}
	var saveErr error
	for key, d := range recent {
		if d.samples() <= a.days[key].samples() {
			continue
		}
		a.days[key] = d
		if err := saveJSON(a.dayPath(key), d); err != nil {
			saveErr = err
		}
	}
	return saveErr
}
