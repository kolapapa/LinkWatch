package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Build reports only from fixed labels, counts and times. Raw notes can contain service names.
func healthText(rows []record, at int64, event bool, now int64) (string, error) {
	var b strings.Builder
	stamp := func(at int64) string { return time.Unix(at, 0).Format(time.RFC3339) }
	report := analyze(rows, now)
	if !event && report.Exam != nil && report.Exam.At == at {
		f := report.Exam
		fmt.Fprintf(&b, "LinkWatch · 网络体检　%s\n", stamp(at))
		for i, line := range []finding{f.WiFi, f.USB} {
			fmt.Fprintf(&b, "\n%s · %s\n主检测 %s，平均耗时 %s\n网关 %s，DNS %s，HTTP(S) %s\n%s\n", []string{"Wi-Fi", "备用"}[i], line.Title, tested(line.Passed, line.Tested), delayLabel(line.Latency), line.Gateway, line.DNS, line.Web, line.Advice)
			fmt.Fprintf(&b, "网页主项 DNS %s，独立 DNS 对照 %s\n", line.Resolution, line.Control)
			if line.Transport != "" {
				fmt.Fprintln(&b, line.Transport)
			}
		}
		if t := f.Trace; t != nil {
			yesNo := func(v bool) string {
				if v {
					return "是"
				}
				return "否"
			}
			fmt.Fprintf(&b, "\nVPN 已连接 %s，本机代理已启用 %s，存在保护条件 %s\n", yesNo(t.VPN), yesNo(t.Proxy), yesNo(t.Guard != ""))
		}
		return b.String(), nil
	}
	if event {
		for _, ev := range report.Events {
			if ev.Start != at {
				continue
			}
			fmt.Fprintf(&b, "LinkWatch · Wi-Fi 事件　%s · %s\n%s 至 %s，%d 轮，接管 %d 次\n仅记录实际采样时刻。\n", ev.Title, ev.Status, stamp(ev.Start), stamp(ev.End), ev.Rounds, ev.Takes)
			for _, r := range rows {
				if r.Kind != "巡检" || r.At < at && r.At != ev.Previous || r.At > ev.End {
					continue
				}
				action := ""
				switch {
				case tookOver(r):
					action = "切至备用线路"
				case r.Action == "恢复原顺序":
					action = "恢复原顺序"
				case r.Action == "切换保护":
					action = "切换受阻"
				case r.Trace != nil && r.Trace.Guard != "":
					action = "存在保护条件"
				}
				fmt.Fprintf(&b, "%s　Wi-Fi %s　备用 %s　%s\n", stamp(r.At), diagnose(r.WiFi).Title, diagnose(r.USB).Title, action)
			}
			return b.String(), nil
		}
	}
	return "", errors.New("记录已更新或过期，请刷新后重试")
}

func delayLabel(ms int) string {
	if ms <= 0 {
		return "无样本"
	}
	return fmt.Sprintf("%d ms", ms)
}

func (d *Desk) ExportHealth(at int64, event bool) error {
	text, err := healthText(d.History(0), at, event, time.Now().Unix())
	if err != nil {
		return err
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "导出脱敏报告", DefaultPath: "LinkWatch-" + time.Unix(at, 0).Format("20060102-150405") + ".txt"})
	if err != nil || path == "" {
		return err
	}
	if filepath.Ext(path) != ".txt" {
		return errors.New("请选择 .txt 文件")
	}
	return os.WriteFile(path, []byte(text), 0600)
}
