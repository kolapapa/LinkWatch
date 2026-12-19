package main

import (
	"reflect"
	"testing"
	"time"
)

func historicalRounds(now int64) []record {
	rows := exampleRounds(now)
	for i := range rows {
		for _, c := range []*check{&rows[i].WiFi, &rows[i].USB} {
			for j := range c.Results {
				t := defaults().Targets[j]
				c.Results[j].Site = t.Address
				c.Results[j].Protocol = t.Protocol
			}
		}
	}
	return rows
}
func TestBacktestIsolation(t *testing.T) {
	e, _, _, _ := scenario(t)
	d := Desk{app: e}
	p := defaults()
	rows := historicalRounds(time.Now().Unix())
	e.history.rows = rows
	e.sw.current = func() network { t.Fatal("unexpected inspection"); return network{} }
	before := e.state()
	result, err := d.Backtest(p)
	if err != nil || len(result.Results) != 5 || result.Actual != 1 || result.Total != 5 {
		t.Fatal(result, err)
	}
	r := result.Results[1]
	if r.Takes != 1 || r.Restores != 1 || r.Used != 5 || result.Results[4].Takes != 0 || result.Results[2].Missing == 0 {
		t.Fatal(result)
	}
	if !reflect.DeepEqual(before, e.state()) || len(e.history.rows) != 5 || e.sw.held != nil {
		t.Fatal("side effects")
	}
	p.Failures = 0
	if _, err := d.Backtest(p); err == nil {
		t.Fatal("invalid draft")
	}
}
func TestBacktestEvidence(t *testing.T) {
	p := defaults()
	for _, tc := range []string{"missing", "guard", "gap", "trace", "changed", "failed", "manual", "settings"} {
		t.Run(tc, func(t *testing.T) {
			rows := historicalRounds(1000)
			switch tc {
			case "missing":
				rows[2].USB = check{}
			case "guard":
				rows[2].Trace.Guard = "VPN"
			case "gap":
				rows[1].At -= 300
			case "trace":
				rows[2].Trace = nil
			case "changed":
				rows[2].WiFi.Results[0].Site = "other.example"
			case "failed":
				rows[2].Trace.Failed = true
			case "manual":
				rows[1].Kind = "手动"
			case "settings":
				rows[1].Kind = "设置"
			}
			r := backtest("", p, rows)
			if r.Takes != 0 || tc == "guard" && r.Protected != 1 || tc == "missing" && r.Missing != 1 {
				t.Fatal(r)
			}
		})
	}
	w := historicalRounds(1000)[0].WiFi
	w.Results = w.Results[:1]
	if _, ok := recordedCheck(p, w, true); !ok {
		t.Fatal("rotation")
	}
	if _, ok := recordedCheck(p, w, false); ok {
		t.Fatal("incomplete recovery")
	}
	p.Full = true
	if _, ok := recordedCheck(p, w, true); ok {
		t.Fatal("full round")
	}
}
