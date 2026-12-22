package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

type snapshot struct {
	Verify                       assurance
	BackupSince, MutedUntil      int64
	NoticeError                  string
	UsageTitle                   string
	Pulse                        [2][16]int
	BackupStatus, BackupReason   string
	BackupExpires, CooldownUntil int64
	Config                       settings
	Last                         verdict
	LastAt                       int64
	Net                          network
	WiFi, USB                    check
	Owned, Busy, Manual          bool
	Next, Updated                int64
	Route, Message, Warning      string
	Count                        int
	Login, NeedsInstall, Preview bool
	Mac, Version                 string
}
type engine struct {
	pingHistory                         map[string][]pingSample
	tunnelPreview                       *tunnelPanel
	events                              eventLog
	live                                bool
	verify                              verifier
	since, reminded, mutedUntil, deepAt int64
	op                                  sync.Mutex
	stopping                            atomic.Bool
	pausing                             atomic.Int32
	mu                                  sync.RWMutex
	view                                snapshot
	usage                               usageTracker
	services                            serviceMonitor
	history                             archive
	sw                                  switcher
	flaps                               switchHistory
	streak                              streak
	cfg                                 settings
	rotation                            int
	refs                                references
	tcp                                 func(link, string, time.Duration) string
	measure                             func(link, int, bool, bool, Rules) check
	previous                            string
	suspended, closed                   bool
	timer                               *time.Timer
	refresh                             chan struct{}
	notify                              func(string)
}

func newEngine(dir string) (*engine, error) {
	return openEngine(switcher{dir: dir, apply: reorder})
}

func openEngine(sw switcher) (*engine, error) {
	dir := sw.dir
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	e := &engine{
		cfg:     settings{Monitor: true, AutoUpdate: true, AllowLocalProxy: true, Rules: defaults()},
		history: archive{dir: dir}, sw: sw,
		refs: make(references), refresh: make(chan struct{}, 1),
	}
	e.tcp = probeTCP
	e.measure = e.refs.measure
	if e.sw.current == nil {
		e.sw.current = func() network { return inspect(e.cfg).protected(e.cfg) }
	}
	// A damaged preference or log must never prevent recovery of the Mac's service order.
	_, statErr := os.Stat(e.sw.path())
	pending := !os.IsNotExist(statErr)
	var recovery error
	if pending {
		recovery = e.sw.recover()
	}
	if err := e.loadSettings(pending); err != nil {
		return nil, errors.Join(recovery, err)
	}
	if err := e.history.load(time.Now()); err != nil {
		return nil, errors.Join(recovery, err)
	}
	e.loadEvents()
	if err := e.history.calendarWarning; err != nil {
		e.view.Warning = strings.TrimSpace(e.view.Warning + " 健康日历加载不完整：" + err.Error())
	}
	e.view.Message = "正在读取网络状态"
	if pending {
		e.view.Message = "启动时已核对并恢复上次网络顺序"
		if recovery != nil {
			e.view.Warning = strings.TrimSpace(e.view.Warning + " " + recovery.Error())
			e.view.Message = "异常退出后需要检查网络顺序"
		}
		e.record(&e.view, record{At: time.Now().Unix(), Kind: "系统", Action: e.view.Message, Note: e.view.Warning})
	}
	e.view.Owned = e.sw.held != nil
	e.loadUsage()
	e.resetServices()
	e.view.Config = e.cfg
	e.view.Count = len(e.history.rows)
	return e, nil
}
func (e *engine) configPath() string { return filepath.Join(e.history.dir, "settings.json") }
func (e *engine) state() snapshot    { e.mu.RLock(); defer e.mu.RUnlock(); return e.view }
func (e *engine) publish(s snapshot) {
	s.Config = e.cfg
	s.Owned = e.sw.held != nil
	if !s.Owned {
		e.since, e.reminded, e.mutedUntil = 0, 0, 0
	} else if e.since == 0 {
		e.since = time.Now().Unix()
	}
	s.BackupSince, s.MutedUntil = e.since, e.mutedUntil
	next := source(s)
	if e.suspended || e.closed {
		next = usageSource{}
	}
	if e.usage.src != next {
		e.sampleUsage(time.Now(), next, true)
	}
	s.UsageTitle = e.usage.title(time.Now(), e.cfg.Budget)
	s.BackupStatus, s.BackupReason, s.BackupExpires = s.readiness()
	s.Count = len(e.history.rows)
	e.mu.Lock()
	e.view = s
	e.mu.Unlock()
	select {
	case e.refresh <- struct{}{}:
	default:
	}
}
func (e *engine) record(v *snapshot, r record) {
	if err := e.history.append(r); err != nil {
		v.Warning = "无法写入历史：" + err.Error()
	}
	if e.events.observe(r) {
		e.saveEvents(v)
	}
	if r.Action != "" && e.cfg.Notify && e.notify != nil {
		go e.notify(r.Action + " · " + r.Note)
	}
}
func (e *engine) start() {
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return
	}
	v := e.state()
	v.Net = e.sw.current()
	v.Route = routeName(v.Net)
	if !e.cfg.Monitor {
		v.Message = "监测已暂停"
	}
	e.publish(v)
	e.schedule(0)
}
func routeName(n network) string {
	switch {
	case n.Default == "":
		return "无默认路由"
	case n.Default == n.WiFi.Device:
		return "Wi-Fi"
	case n.Default == n.USB.Device && n.backupLabel() != "":
		return n.backupLabel()
	case n.Default == n.USB.Device:
		return "备用线路"
	default:
		return n.Default
	}
}
func (e *engine) schedule(delay time.Duration) {
	if e.timer != nil {
		e.timer.Stop()
	}
	e.timer = nil
	if e.closed || e.suspended || !e.cfg.Monitor {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(delay, func() {
		e.op.Lock()
		defer e.op.Unlock()
		if e.timer == t && !e.suspended && !e.closed && e.cfg.Monitor {
			e.cycle(false)
		}
	})
	e.timer = t
}
func (e *engine) wake(sleep bool) {
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return
	}
	e.suspended = sleep
	if sleep {
		e.stopVerification()
		e.stopServices()
	}
	e.streak = streak{}
	e.schedule(5 * time.Second)
	v := e.state()
	v.Verify = assurance{}
	v.Next = 0
	v.Last = verdict{}
	v.LastAt = 0
	if !sleep && e.cfg.Monitor {
		v.Next = time.Now().Unix() + 5
	}
	e.publish(v)
}
func (e *engine) manual() error {
	// A scheduled round finishes within a few seconds; queue behind it instead of refusing.
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed || e.suspended {
		return errors.New("监测服务暂不可用")
	}
	e.cycle(true)
	return nil
}

// Scheduled rounds alone advance the failure and recovery counters.
func (e *engine) cycle(manual bool) {
	v := e.state()
	old := v.Net
	v.Busy, v.Manual = true, manual
	e.publish(v)
	v.Busy, v.Manual = false, false
	n := e.sw.current()
	v.Net = n
	v.Route = routeName(n)
	kind := "巡检"
	if manual {
		kind = "手动"
	}
	if !old.sameEnvironment(n) || v.LastAt > 0 && time.Now().Unix()-v.LastAt > int64(v.Last.Delay+65) {
		e.streak = streak{}
	}
	if !old.sameEnvironment(n) {
		if old.WiFi.Device != n.WiFi.Device {
			v.Pulse[0] = [16]int{}
		}
		if old.USB.Device != n.USB.Device || old.USB.Name != n.USB.Name {
			v.Pulse[1] = [16]int{}
		}
		v.USB = check{}
	}
	owned := e.sw.held != nil
	deep := owned && !manual && time.Now().Unix()-e.deepAt >= 900
	if deep {
		e.deepAt = time.Now().Unix()
	}
	w := e.measure(n.WiFi, e.rotation, manual || owned || e.streak.Failed > 0, manual, e.cfg.Rules)
	e.rotation++
	e.checkTCP(&w, n.WiFi)
	compare := w.TCPState == down && (owned || n.Default == n.WiFi.Device && n.Guard == "")
	v.WiFi = w
	now := time.Now().Unix()
	guard := e.flaps.guard(now, owned, n.Guard)
	verify := !manual && now >= e.flaps.until && e.streak.needBackup(e.cfg.Rules, owned, w)
	u := check{}
	if n.USB.IP == "" {
		u = check{At: time.Now().Unix(), State: absent}
	} else if manual || compare || owned || verify || n.Default == n.USB.Device || (e.cfg.Standby && time.Now().Unix()-v.USB.At >= 900) {
		u = e.measure(n.USB, e.rotation, manual || deep || verify || compare, manual, e.cfg.Rules)
		if manual || compare {
			e.checkTCP(&u, n.USB)
		}
	}
	if u.State != "" {
		v.USB = u
	}
	trace := &roundTrace{Before: lineRole(n), Auto: e.cfg.Auto, VPN: n.VPN != "", Proxy: n.LocalProxy, Guard: n.Guard, Voters: e.cfg.voters()}
	msg := "手动诊断 · 不计入自动切换"
	if manual && w.TCPState != "" {
		msg = tcpSummary(w, u) + " · " + msg
	}
	action := ""
	if !manual {
		if owned && (!slices.Equal(n.Order, e.sw.held.After) || n.Default != n.USB.Device) {
			guard = "出口或服务顺序改变"
		}
		if !owned && guard == "" && n.Default != n.WiFi.Device {
			guard = "当前出口并非 Wi-Fi，不改动"
		}
		if e.stopping.Load() || e.pausing.Load() > 0 {
			guard = "正在停用，跳过切换"
		}
		d := e.cfg.decide(e.streak, owned, w, u, guard, e.cfg.Auto)
		if w.Diagnostics != "" {
			d.Reason = w.Diagnostics + " · " + d.Reason
		}
		trace.Guard, trace.Path, trace.Move = guard, d.Path, d.Move
		e.streak = d.Counts
		v.Last = d
		msg = d.Reason
		var err error
		switch d.Move {
		case "restore":
			msg += " · 本次接管 " + e.takeoverSummary(time.Now().Unix())
			err = e.sw.restore()
			action = "恢复原顺序"
		case "take":
			e.deepAt = time.Now().Unix()
			err = e.sw.take(n)
			action = "切至备用线路"
		}
		if err == nil {
			e.flaps.track(time.Now().Unix(), d.Move)
			v.CooldownUntil = e.flaps.until
		}
		if err != nil {
			trace.Failed = true
			action = "切换保护"
			v.Warning = err.Error()
			msg = "自动切换已暂停 · " + err.Error()
			v.Last.Reason = msg
			v.Last.Path = []string{"hold"}
			v.Last.Move = ""
			v.Last.Delay = e.cfg.Retry
			e.cfg.Auto = false
			if p := saveJSON(e.configPath(), e.cfg); p != nil {
				v.Warning += "；设置保存失败"
			}
		}
		if action != "" {
			v.Net = e.sw.current()
			v.Route = routeName(v.Net)
		}
		if action == "" {
			switch {
			case v.Route != routeName(old):
				action = "默认出口变化"
			case old.USB.IP != "" && n.USB.IP == "":
				action = "备用线路已断开"
			case old.USB.IP == "" && n.USB.IP != "":
				action = "备用线路已连接"
			case e.previous != "" && e.previous != msg:
				action = "状态变化"
			}
		}
		e.previous = msg
	}
	v.Updated = time.Now().Unix()
	v.Message = msg
	if !manual {
		v.LastAt = v.Updated
		for i, c := range []check{w, u} {
			p := &v.Pulse[i]
			copy(p[:], p[1:])
			p[len(p)-1] = c.latency()
			if c.State == down || c.State == absent {
				p[len(p)-1] = -1
			}
		}
		v.Next = v.LastAt + int64(v.Last.Delay)
		e.schedule(time.Duration(v.Last.Delay) * time.Second)
	}
	switched := old.Default != "" && old.Default != v.Net.Default
	if !old.sameEnvironment(v.Net) {
		e.stopVerification()
		v.Verify = assurance{}
	}
	e.beginVerification(&v, switched && !manual, deep || manual || v.Verify.WebFailed || (w.State == unknown && w.Diagnostics != ""))
	trace.After, trace.Owned = lineRole(v.Net), e.sw.held != nil
	e.record(&v, record{Trace: trace, At: v.Updated, Interval: v.Last.Delay, Kind: kind, Route: v.Route, Action: action, WiFi: w, USB: u, Note: msg})
	e.publish(v)
	if !manual {
		e.beginServices(v.Net, false, false)
	}
}
func (e *engine) configure(key string, val int) error {
	if (key == "monitor" || key == "auto") && val == 0 {
		e.pausing.Add(1)
		defer e.pausing.Add(-1)
	}
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	cfg := e.cfg
	on := val == 1
	v := e.state()
	switch key {
	case "autoUpdate", "notify", "trayMode", "theme", "tunnelWatch", "tunnelRepair", "hideTunnel":
		switch key {
		case "theme":
			if val < themeAurora || val > themeApricot {
				return errors.New("未知界面主题")
			}
			cfg.Theme = val
		case "hideTunnel":
			cfg.HideTunnel = on
		case "tunnelWatch":
			cfg.TunnelWatch = on
			if !on {
				cfg.TunnelRepair = false
			}
		case "tunnelRepair":
			cfg.TunnelRepair = on
			if on {
				cfg.TunnelWatch = true
			}
		case "autoUpdate":
			cfg.AutoUpdate = on
		case "notify":
			cfg.Notify = on
		case "trayMode":
			if val < 0 || val > trayBudget {
				return errors.New("未知菜单栏样式")
			}
			cfg.TrayMode = val
		}
		if err := saveJSON(e.configPath(), cfg); err != nil {
			return err
		}
		e.cfg = cfg
		if key == "tunnelWatch" || key == "tunnelRepair" {
			e.stopVerification()
			v.Verify = assurance{}
			e.verify.alert = ""
			e.verify.lastPeers = nil
			if cfg.TunnelWatch {
				e.beginVerification(&v, false, true)
			}
		}
		if key == "notify" {
			v.NoticeError = ""
			note := "系统通知已关闭"
			if on {
				note = "系统通知已开启"
			}
			e.record(&v, record{At: time.Now().Unix(), Kind: "设置", Route: v.Route, Action: "更改设置", Note: note})
		}
		e.publish(v)
		return nil
	case "monitor":
		cfg.Monitor = on
		if !on {
			cfg.Auto = false
		}
	case "auto":
		cfg.Auto = on
		if on {
			cfg.Monitor = true
		}
	case "allowSplitVPN", "allowLocalProxy":
		if e.sw.held != nil {
			return errors.New("接管中，请先恢复原顺序再调整保护条件")
		}
		if key == "allowSplitVPN" {
			cfg.AllowSplitVPN = on
		} else {
			cfg.AllowLocalProxy = on
		}
	case "standby":
		cfg.Standby = on
	default:
		return errors.New("未知设置")
	}
	if cfg.Auto && e.sw.held == nil {
		if _, err := os.Stat(e.sw.path()); !os.IsNotExist(err) {
			return errors.New("存在未处理快照，请先重启并核对")
		}
	}
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	if !cfg.Monitor {
		e.stopVerification()
		v.Verify = assurance{}
		e.stopServices()
	}
	e.streak = streak{}
	var err error
	v.Warning = ""
	if key == "allowSplitVPN" || key == "allowLocalProxy" {
		v.Net = e.sw.current()
		v.Route = routeName(v.Net)
	}
	if !cfg.Auto && e.sw.held != nil {
		err = e.sw.restore()
		v.Net = e.sw.current()
		v.Route = routeName(v.Net)
		if err != nil {
			v.Warning = err.Error()
		}
	}
	v.Next = 0
	v.Last = verdict{}
	v.LastAt = 0
	v.Message = "监测已暂停"
	if cfg.Monitor {
		v.Next = time.Now().Unix() + 1
		v.Message = "设置已更新"
	}
	e.schedule(time.Second)
	note := map[string]string{"monitor": "定时监测", "auto": "自动切换", "standby": "备用巡检", "allowSplitVPN": "允许分流 VPN 下切换", "allowLocalProxy": "允许本机代理下切换"}[key] + map[bool]string{true: "已开启", false: "已关闭"}[on]

	e.record(&v, record{At: time.Now().Unix(), Kind: "设置", Route: v.Route, Action: "更改设置", Note: note})
	e.publish(v)
	return err
}

// setBackup pins the backup line to a macOS network service; "" picks one automatically.
func (e *engine) setBackup(name string) error {
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed || e.sw.held != nil {
		return errors.New("接管中或正在退出，请先恢复原顺序再更换备用线路")
	}
	if name == e.cfg.Backup {
		return nil
	}
	if name != "" {
		list, err := backups()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(list, func(l link) bool { return l.Name == name }) {
			return errors.New("没有找到这个网络服务，或它不能作为备用线路")
		}
	}
	cfg := e.cfg
	cfg.Backup = name
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	e.streak = streak{}
	v := e.state()
	v.Net = e.sw.current()
	v.Route = routeName(v.Net)
	v.USB = check{}
	v.Pulse[1] = [16]int{}
	v.Last, v.LastAt = verdict{}, 0
	note := "自动识别"
	if name != "" {
		note = "指定 " + e.cfg.alias(name)
	}
	if v.Net.USB.Name != "" && name == "" {
		note += " · 当前 " + v.Net.backupLabel()
	}
	v.Message = "备用线路 · " + note
	if e.cfg.Monitor && !e.suspended {
		v.Next = time.Now().Unix() + 1
		e.schedule(time.Second)
	}
	e.record(&v, record{At: time.Now().Unix(), Kind: "设置", Route: v.Route, Action: "更换备用线路", Note: note})
	e.publish(v)
	return nil
}

func validAlias(alias string) bool {
	return utf8.RuneCountInString(alias) <= 24 && strings.IndexFunc(alias, unicode.IsControl) < 0
}

// setAlias gives a network service a display name inside LinkWatch. An empty
// alias removes it. macOS settings are left alone.
func (e *engine) setAlias(name, alias string) error {
	alias = strings.TrimSpace(alias)
	if name == "" || len(name) > 256 {
		return errors.New("没有可命名的网络服务")
	}
	if !validAlias(alias) {
		return errors.New("别名最多 24 个字符，且不能包含换行等控制字符")
	}
	if alias == name {
		alias = ""
	}
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	if e.cfg.Aliases[name] == alias {
		return nil
	}
	next, err := withEntry(e.cfg.Aliases, name, alias)
	if err != nil {
		return err
	}
	cfg := e.cfg
	cfg.Aliases = next
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	v := e.state()
	v.Net = v.Net.describe(cfg)
	v.Route = routeName(v.Net)
	note := name + " → " + cfg.alias(name)
	if alias == "" {
		note = name + " · 已清除别名"
	}
	e.record(&v, record{At: time.Now().Unix(), Kind: "设置", Route: v.Route, Action: "修改别名", Note: note})
	e.publish(v)
	return nil
}

// setIcon picks the illustration for a network service; "" returns to the guess.
func (e *engine) setIcon(name, kind string) error {
	if name == "" || len(name) > 256 {
		return errors.New("没有可设置的网络服务")
	}
	if kind != "" && !slices.Contains(kinds, kind) {
		return errors.New("不支持的设备图标")
	}
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed {
		return errors.New("正在退出")
	}
	if e.cfg.Icons[name] == kind {
		return nil
	}
	next, err := withEntry(e.cfg.Icons, name, kind)
	if err != nil {
		return err
	}
	cfg := e.cfg
	cfg.Icons = next
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	v := e.state()
	v.Net = v.Net.describe(cfg)
	e.publish(v)
	return nil
}

// withEntry returns a copy of m with key set to val, or removed when val is "".
// Snapshots handed to the UI share the old map, so it is never edited in place.
func withEntry(m map[string]string, key, val string) (map[string]string, error) {
	next := maps.Clone(m)
	if next == nil {
		next = map[string]string{}
	}
	if val == "" {
		delete(next, key)
	} else {
		if _, ok := next[key]; !ok && len(next) >= 32 {
			return nil, errors.New("最多保存 32 项")
		}
		next[key] = val
	}
	if len(next) == 0 {
		return nil, nil
	}
	return next, nil
}
func (e *engine) saveRules(p, expected Rules, confirmedAuto bool) error {
	if err := p.validate(); err != nil {
		return err
	}
	e.op.Lock()
	defer e.op.Unlock()
	if e.closed || e.stopping.Load() || e.sw.held != nil {
		return errors.New("已接管或正在退出，暂不可修改策略")
	}
	if e.cfg.Auto && !confirmedAuto {
		return errors.New("自动切换刚刚开启，请重新确认保存")
	}
	if !reflect.DeepEqual(e.cfg.Rules, expected) {
		return errors.New("生效策略已变化，请撤销草稿后重新编辑")
	}
	if reflect.DeepEqual(p, expected) {
		return nil
	}
	cfg := e.cfg
	cfg.Rules = p
	if err := saveJSON(e.configPath(), cfg); err != nil {
		return err
	}
	e.cfg = cfg
	e.streak = streak{}
	v := e.state()
	v.LastAt = 0
	v.Last = verdict{}
	v.Message = "策略已保存，轮次已清零"
	e.stopVerification()
	v.Verify = assurance{}
	if p.CriticalTCP != expected.CriticalTCP || !reflect.DeepEqual(p.Targets, expected.Targets) || p.MaxPass != expected.MaxPass {
		v.WiFi = check{}
		v.USB = check{}
		v.Pulse = [2][16]int{}
		e.rotation = 0
	}
	if e.cfg.Monitor && !e.suspended {
		v.Next = time.Now().Unix() + 1
		e.schedule(time.Second)
	}
	note := p.summary()
	e.record(&v, record{At: time.Now().Unix(), Kind: "设置", Route: v.Route, Action: "策略已更新", Note: note})
	e.publish(v)
	return nil
}
func (e *engine) shutdown() error {
	e.stopping.Store(true)
	e.op.Lock()
	defer e.op.Unlock()
	e.closed = true
	e.stopVerification()
	e.stopServices()
	e.schedule(0)
	e.sampleUsage(time.Now(), usageSource{}, true)
	return e.sw.restore()
}
