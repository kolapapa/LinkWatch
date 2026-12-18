package main

import (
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

type Desk struct{ app *engine }

func versionLabel() string {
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
	s.Login = mygo.App.OpenAtLogin()
	s.Mac = macKind()
	s.Version = versionLabel()
	return s
}
func (d *Desk) History(since int64) []record {
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	cut := max(since, time.Now().Add(-week).Unix())
	i := len(e.history.rows)
	for i > 0 && e.history.rows[i-1].At >= cut {
		i--
	}
	return slices.Clone(e.history.rows[i:])
}
func (d *Desk) Check() error { return d.app.manual() }
func confirm(title, desc, button string) bool {
	r, e := mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageWarning, Title: "LinkWatch", Message: title, Detail: desc, Buttons: []string{"取消", button}, DefaultButton: 0, CancelButton: 0})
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
	n := d.app.state().Net
	s, ok := traffic.sample(n.WiFi.Device, n.USB.Device)
	return rates{WiFi: s[0], USB: s[1], OK: ok}
}
func (d *Desk) Change(key string, value int) error {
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
	if !confirm("清空本地历史？", "所有探测和切换记录将永久删除，不会改变设置或恢复快照。", "清空") {
		return nil
	}
	e := d.app
	e.op.Lock()
	defer e.op.Unlock()
	if err := e.history.clear(); err != nil {
		return err
	}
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
func runUI(e *engine) {
	exe, _ := os.Executable()
	home, _ := os.UserHomeDir()
	needsInstall := outsideApplications(exe, home)
	e.view.NeedsInstall = needsInstall
	d := &Desk{e}
	mygo.Bind(d)
	web, _ := fs.Sub(files, "web")
	mygo.SetFrontend(web)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	e.notify = func(text string) {
		err := mygo.NewNotification(mygo.NotificationOptions{Title: "LinkWatch", Body: text, Silent: true}).Show()
		if err != nil {
			log.Print(err)
		}
	}
	mygo.App.WhenReady(func() {
		url := "/"
		if slices.Contains(os.Args[1:], "--strategy") {
			url = "/#strategy"
		}
		w := mygo.NewWindow(mygo.WindowOptions{Title: "LinkWatch · 双网守望", URL: url, Width: 1080, Height: 754, MinWidth: 830, MinHeight: 610, Hidden: mygo.App.WasOpenedAtLogin(), StateKey: "overview"})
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
		name := "LinkWatch " + versionLabel()
		status := &mygo.MenuItem{Label: name + " · 读取中", Disabled: true}
		action := func(label string, f func() error) *mygo.MenuItem {
			return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					if err := f(); err != nil {
						mygo.Dialog.Error("LinkWatch", err.Error())
					}
				}()
			}}
		}
		toggle := func(key string, enabled func(snapshot) bool) *mygo.MenuItem {
			return action(key, func() error {
				on := 1
				if enabled(e.state()) {
					on = 0
				}
				return d.Change(key, on)
			})
		}
		monitor := toggle("monitor", func(s snapshot) bool { return s.Config.Monitor })
		auto := toggle("auto", func(s snapshot) bool { return s.Config.Auto || s.Owned })
		menu := mygo.NewMenu([]*mygo.MenuItem{
			status, mygo.Separator(),
			{Label: "打开双网守望", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
			action("立即诊断两条线路", d.Check), mygo.Separator(), monitor, auto, mygo.Separator(),
			{Label: "退出 LinkWatch", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		})
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "linkwatch", Icon: icon, IconIsTemplate: true, ToolTip: "LinkWatch", Menu: menu})
		if err != nil {
			mygo.Dialog.Error("菜单栏初始化失败", err.Error())
			mygo.App.Quit()
			return
		}
		tray.SetAccessibilityLabel("LinkWatch · 双网守望")
		go func() {
			for range e.refresh {
				s := e.state()
				mygo.RunOnMain(func() {
					label := "—"
					switch {
					case s.Route == "Wi-Fi":
						label = "Wi-Fi"
					case s.Net.USB.Device != "" && s.Net.Default == s.Net.USB.Device:
						label = "备用"
					}
					if !s.Config.Monitor {
						label = "暂停"
					} else if s.WiFi.State == down && !s.Owned {
						label += " !"
					}
					tray.SetTitle(label)
					tray.SetToolTip(s.Message)
					status.SetLabel(name + " · " + s.Route)
					subtitle := s.Message
					if s.Net.Guard != "" && s.Config.Monitor {
						subtitle = s.Net.Guard
					}
					status.SetSubtitle(subtitle)
					monitor.SetLabel("开始监测")
					if s.Config.Monitor {
						monitor.SetLabel("暂停监测并解除接管")
					}
					auto.SetLabel("开启自动切换…")
					if s.Config.Auto || s.Owned {
						auto.SetLabel("关闭自动切换并恢复")
					}
				})
				changed.Broadcast("state")
			}
		}()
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
	mygo.App.SetName("LinkWatch")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	e, err := newEngine(filepath.Join(home, "Library", "Application Support", "LinkWatch"))
	if err != nil {
		log.Fatal(err)
	}
	runUI(e)
}
