package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

type updateState struct {
	Phase, Version, Message string
	Downloaded, Total       int64
}

type Updates struct {
	app       *engine
	mu        sync.Mutex
	status    updateState
	pending   *mygo.Update
	cancel    context.CancelFunc
	automatic bool
	next      time.Time
}

func (u *Updates) Status() updateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

func (u *Updates) init() {
	u.status = updateState{Phase: "idle", Message: "从 GitHub 获取稳定版"}
	if u.app.state().Preview {
		u.status = updateState{Phase: "disabled", Message: "Preview 不安装正式版更新，请重新运行 ./build.sh"}
	} else if u.app.state().NeedsInstall || !mygo.Updater.Enabled() {
		u.status = updateState{Phase: "disabled", Message: "请使用安装在可写「应用程序」目录的 Apple Silicon 正式版"}
	} else if v := mygo.Updater.RolledBack(); v != "" {
		u.status.Message = "上次升级未能启动，已回退并跳过 v" + v
	}
}

func canDownload(s snapshot, automatic bool) bool {
	if s.Owned || s.Net.Default == "" || s.Net.Default == s.Net.USB.Device {
		return false
	}
	if !automatic {
		return true
	}
	return s.Config.AutoUpdate && s.Config.Monitor && s.Net.Default == s.Net.WiFi.Device && s.WiFi.State == good && (s.Net.Guard == "" || s.Net.USB.IP == "")
}

func (u *Updates) allowed(automatic bool) bool {
	s := u.app.state()
	return canDownload(s, automatic) && route("default") == s.Net.Default
}

func (u *Updates) networkChanged(s snapshot) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cancel != nil && !canDownload(s, u.automatic) {
		u.cancel()
	}
}

func (u *Updates) schedule(ctx context.Context) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			u.start(ctx, true)
			timer.Reset(5 * time.Minute)
		}
	}
}

func (u *Updates) Action() error {
	if u.Status().Phase == "ready" {
		if !confirm("重启并安装新版本？", "重启会短暂停止巡检。请先保存尚未提交的策略修改。", "重启并安装") {
			return nil
		}
		e := u.app
		e.op.Lock()
		defer e.op.Unlock()
		if e.closed || e.suspended || e.sw.held != nil || !canDownload(e.state(), false) {
			return errors.New("接管、休眠或无可用主线路时无法重启更新")
		}
		if _, err := os.Stat(e.sw.path()); !os.IsNotExist(err) {
			return errors.New("请先处理待恢复的网络顺序")
		}
		e.stopping.Store(true)
		mygo.App.Relaunch()
		return nil
	}
	return u.start(context.Background(), false)
}

func (u *Updates) start(ctx context.Context, automatic bool) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cancel != nil || u.status.Phase == "disabled" || u.status.Phase == "ready" || automatic && time.Now().Before(u.next) {
		return nil
	}
	if !canDownload(u.app.state(), automatic) {
		return errors.New("当前没有主线路，已推迟更新以节省备用流量")
	}
	ctx, u.cancel = context.WithTimeout(ctx, 3*time.Minute)
	u.automatic = automatic
	up := u.pending
	u.status = updateState{Phase: "busy", Message: "正在检查更新…"}
	if up != nil {
		u.status = downloadState(up.Version, 0, 0)
	}
	go u.run(ctx, up, automatic)
	return nil
}

func downloadState(version string, downloaded, total int64) updateState {
	message := "正在下载 v" + version
	if total > 0 && downloaded >= total {
		message = "正在验证 v" + version
	}
	return updateState{Phase: "busy", Version: version, Message: message, Downloaded: downloaded, Total: total}
}

func (u *Updates) progress(version string, n, total int64) {
	u.mu.Lock()
	u.status = downloadState(version, n, total)
	u.mu.Unlock()
	changed.Broadcast("download")
}

func (u *Updates) run(ctx context.Context, up *mygo.Update, automatic bool) {
	changed.Broadcast("update")
	var err error
	install := automatic || up != nil
	if !u.allowed(automatic) {
		err = context.Canceled
	} else if up == nil {
		up, err = mygo.Updater.Check(ctx)
	}
	out := updateState{Phase: "idle", Message: "已是最新版本 · " + time.Now().Format("01-02 15:04")}
	if err == nil && up != nil {
		out.Version = up.Version
		if install {
			if !u.allowed(automatic) {
				err = context.Canceled
			} else {
				u.progress(up.Version, 0, 0)
				err = up.Install(ctx, func(n, total int64) {
					u.progress(up.Version, n, total)
				})
			}
			if err == nil {
				out.Phase = "ready"
				out.Message = "已验证 v" + up.Version + "，退出时自动安装"
			}
		} else {
			out.Phase = "available"
			out.Message = "发现新版本 v" + up.Version
		}
	}
	if err != nil {
		out = updateState{Phase: "idle", Message: "更新失败，请检查网络或稍后重试。当前版本已保留"}
		if errors.Is(err, context.Canceled) {
			out.Message = "更新已暂停"
		} else {
			log.Print("更新失败：", err)
		}
		up = nil
	}
	u.mu.Lock()
	u.status = out
	u.pending = up
	u.cancel()
	u.cancel = nil
	u.next = time.Now().Add(12 * time.Hour)
	if err != nil || out.Phase == "available" {
		u.next = time.Now().Add(time.Hour)
	}
	u.mu.Unlock()
	changed.Broadcast("update")
}
