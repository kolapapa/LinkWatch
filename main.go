package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

//go:embed web
var files embed.FS

//go:embed assets/tray.png
var icon []byte
var changed = mygo.NewEvent[string]("changed")

// Only the release build opts into the installed app's data and routing controls.
var appName = "LinkWatch Preview"

func openAppEngine(support, name string) (*engine, error) {
	dir := filepath.Join(support, name)
	if name == "LinkWatch" {
		return newEngine(dir)
	}
	e, err := openEngine(switcher{dir: dir, apply: func([]service, []service) error {
		return errors.New("Preview 不修改系统网络顺序")
	}})
	if err != nil {
		return nil, err
	}
	e.cfg.Auto, e.cfg.AutoUpdate, e.cfg.TunnelRepair = false, false, false
	e.view.Config = e.cfg
	e.view.Preview = true
	return e, nil
}

type Desk struct{ app *engine }

func versionLabel() string {
	if appName != "LinkWatch" {
		return "Preview"
	}
	if version := mygo.App.Version(); version != "" {
		return "v" + version
	}
	return "开发版"
}

func outsideApplications(exe, home string) bool {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" {
		return false
	}
	return !strings.HasPrefix(app, "/Applications/") &&
		(home == "" || !strings.HasPrefix(app, filepath.Join(home, "Applications")+"/"))
}

func (d *Desk) State() snapshot {
	s := d.app.state()
	if len(s.Config.PeerAliases) > 0 {
		peers := slices.Clone(s.Verify.Tunnel.Peers)
		for i, p := range peers {
			if alias := s.Config.PeerAliases[p.peerID]; alias != "" {
				peers[i].Name = alias
			}
		}
		s.Verify.Tunnel.Peers = peers
	}
	s.Login = !s.Preview && mygo.App.OpenAtLogin()
	s.Mac = macKind()
	s.Version = versionLabel()
	return s
}
func (d *Desk) History(since int64) []record {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	return slices.Clone(e.history.since(max(since, time.Now().Add(-week).Unix())))
}
func (d *Desk) Check() error { return d.app.manual() }
func confirm(title, desc, button string) bool {
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageWarning, Title: appName, Message: title, Detail: desc, Buttons: []string{"取消", button}, DefaultButton: 0, CancelButton: 0})
	return e == nil && r.Button == 1
}
func (d *Desk) Policy() Rules   { return d.app.state().Config.Rules }
func (d *Desk) Defaults() Rules { return defaults() }
func (d *Desk) SaveRules(p, expected Rules) error {
	auto := d.app.state().Config.Auto
	if auto && !confirm("更新正在使用的自动切换策略？", "保存后清零轮次，从下轮巡检开始使用新规则。不会关闭 VPN 或更改代理。\n"+p.summary(), "保存策略") {
		return errors.New("未保存，保留草稿")
	}
	return d.app.saveRules(p, expected, auto)
}

// Backups lists the services that can serve as the backup line.
func (d *Desk) Backups() ([]link, error)          { return backups() }
func (d *Desk) SetBackup(name string) error       { return d.app.setBackup(name) }
func (d *Desk) SetAlias(name, alias string) error { return d.app.setAlias(name, alias) }
func (d *Desk) SetIcon(name, kind string) error   { return d.app.setIcon(name, kind) }

// Rates reports both lines' live throughput, measured from interface counters.
func (d *Desk) Rates() rates {
	return traffic.rates(d.app.state().Net)
}
func (m *meter) rates(n network) rates {
	s, ok := m.sample(n.WiFi.Device, n.USB.Device)
	return rates{WiFi: s[0], USB: s[1], OK: ok}
}
func (d *Desk) Change(key string, value int) error {
	if d.app.state().Preview {
		switch key {
		case "auto", "autoUpdate", "login", "tunnelRepair":
			return errors.New("Preview 仅用于监测和模拟，已禁用此操作")
		}
	}
	if key == "auto" && value == 1 && !confirm("允许自动调整 Mac 网络优先级？", "Wi-Fi 故障达到策略阈值，且备用线路通过验证后，新连接会优先走备用线路（可能消耗手机流量）。恢复达标后切回。切换可能中断会议、SSH 或 VPN，部分 VPN 需重新认证。公网路由被隧道接管时不会切换。请先核对偏好设置中的 VPN 和代理选项。", "开启自动切换") {
		return nil
	}
	if (key == "allowSplitVPN" || key == "allowLocalProxy") && value == 1 && d.app.state().Config.Auto && !confirm("放宽自动切换保护？", "切换可能使现有 VPN 或代理连接暂时中断，部分连接需重新认证。应用不会关闭 VPN，也不会替你重连。", "允许") {
		return nil
	}
	if key == "login" {
		return mygo.App.SetOpenAtLogin(value == 1)
	}
	return d.app.configure(key, value)
}
func (d *Desk) Clear() error {
	if !confirm("清空本地历史？", "所有探测、故障事件、备用流量统计、切换记录和 90 天健康日历将永久删除，不会改变设置或恢复快照。", "清空") {
		return nil
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if err := e.history.clear(); err != nil {
		return err
	}
	if err := os.Remove(e.eventsPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	e.events = eventLog{}
	e.pingHistory = nil
	if err := e.clearUsage(); err != nil {
		return err
	}
	clear(e.refs)
	e.resetServices()
	e.publish(e.state())
	return nil
}
func (d *Desk) Export() error {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "导出最近 7 天", DefaultPath: "LinkWatch-" + time.Now().Format("2006-01-02") + ".csv"})
	if err != nil || path == "" {
		return err
	}
	if filepath.Ext(path) != ".csv" {
		return errors.New("请选择 .csv 文件")
	}
	rows := d.History(0)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	return errors.Join(writeCSV(f, rows), f.Close())
}
func bindUI(e *engine, updates *Updates) *Panel {
	e.usage.read = readCounters
	exe, _ := os.Executable()
	home, _ := os.UserHomeDir()
	needsInstall := outsideApplications(exe, home)
	e.view.NeedsInstall = needsInstall
	d := &Desk{e}
	mygo.Bind(d)
	panel := &Panel{desk: d, traffic: meter{read: readCounters}}
	mygo.Bind(panel)
	mygo.Bind(updates)
	web, _ := fs.Sub(files, "web")
	mygo.SetFrontend(web)
	return panel
}

func runUI(e *engine, updates *Updates) {
	panel := bindUI(e, updates)
	needsInstall := e.state().NeedsInstall
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	e.notify = func(text string) {
		err := mygo.NewNotification(mygo.NotificationOptions{Title: appName, Body: text, Silent: true}).Show()
		if err != nil {
			log.Print(err)
			e.op.Lock()
			v := e.state()
			v.NoticeError = "系统通知发送失败，请检查 macOS 通知权限"
			e.publish(v)
			e.op.Unlock()
		}
	}
	mygo.App.WhenReady(func() {
		updates.init()
		url := "/"
		if slices.Contains(os.Args[1:], "--strategy") {
			url = "/#strategy"
		}
		w := mygo.NewWindow(mygo.WindowOptions{Title: appName + " · 双网守望", URL: url, Width: 1080, Height: 754, MinWidth: 830, MinHeight: 610, Hidden: mygo.App.WasOpenedAtLogin(), StateKey: "overview"})
		// Keep a way back to the window if a menu bar manager hides an uninstalled app.
		if needsInstall || !mygo.App.WasOpenedAtLogin() {
			mygo.App.Dock.Show()
		}
		show := func() {
			mygo.App.Dock.Show()
			if w.IsMinimized() {
				w.Restore()
			}
			w.Show()
			w.Focus()
		}
		w.OnClose(func(evt *mygo.CloseEvent) {
			if !evt.Quitting {
				evt.PreventDefault()
				w.Hide()
				if !needsInstall {
					mygo.App.Dock.Hide()
				}
			}
		})
		mygo.App.OnSecondInstance(func([]string, string) { show() })
		mygo.App.OnActivate(func(visible bool) {
			if !visible {
				show()
			}
		})
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "linkwatch", Icon: icon, IconIsTemplate: true, MonospacedTitle: true, ToolTip: appName})
		if err != nil {
			mygo.Dialog.Error("菜单栏初始化失败", err.Error())
			mygo.App.Quit()
			return
		}
		tray.SetAccessibilityLabel(appName + " · 双网守望")
		panel.main, panel.show, panel.tray = w, show, tray
		tray.OnClick(panel.Toggle)
		tray.OnRightClick(panel.Toggle)
		if !e.state().Preview {
			mygo.Updater.ConfirmStart()
		}
		if updates.Status().Phase != "disabled" {
			go updates.schedule(ctx)
		}
		go e.watchUsage(ctx)
		go e.watchTray(ctx, tray, updates)
		mygo.Power.OnSuspend(func() { go e.wake(true) })
		mygo.Power.OnResume(func() { go e.wake(false) })
		go e.start()
	})
	mygo.App.OnQuit(func() {
		if err := e.shutdown(); err != nil {
			log.Print("未能恢复网络：", err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
func main() {
	mygo.App.SetName(appName)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	e, err := openAppEngine(filepath.Join(home, "Library", "Application Support"), appName)
	if err != nil {
		log.Fatal(err)
	}
	e.live = true
	runUI(e, &Updates{app: e})
}
