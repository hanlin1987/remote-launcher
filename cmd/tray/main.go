package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/local/remote-launcher/internal/autostart"
	"github.com/local/remote-launcher/internal/brightness"
	"github.com/local/remote-launcher/internal/config"
	"github.com/local/remote-launcher/internal/executor"
	"github.com/local/remote-launcher/internal/logger"
	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/netutil"
	"github.com/local/remote-launcher/internal/process"
	"github.com/local/remote-launcher/internal/settingsui"
	"github.com/local/remote-launcher/internal/shutdown"
	"github.com/local/remote-launcher/internal/singleinstance"
	"github.com/local/remote-launcher/internal/tray"
	"github.com/local/remote-launcher/internal/transport"
)

const (
	// 关机命令不是某个启动条目，用一个保留 id 让网页能明确识别
	// 「这台电脑的服务端支持关机」。旧版 exe 只会回 {"ok":true}。
	shutdownEventID = "__shutdown__"
	// 关机宽限秒数：给 HTTP 响应留时间，也让用户能在电脑上取消。
	shutdownGraceSeconds = 10
)

func main() {
	debug.SetGCPercent(80)

	// --restart 由托盘菜单的「重新启动」拉起：等旧实例退出并释放互斥后接管。
	restarting := len(os.Args) > 1 && os.Args[1] == "--restart"

	var release func()
	var ok bool
	var err error
	if restarting {
		for i := 0; i < 30; i++ {
			release, ok, err = singleinstance.Acquire(`Local\RemoteLauncherSingleInstance`)
			if ok {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !ok {
			return
		}
	} else {
		release, ok, err = singleinstance.Acquire(`Local\RemoteLauncherSingleInstance`)
		if err != nil {
			return
		}
		// 单实例：已有实例运行时，本次启动当作"打开设置窗口"
		if !ok {
			_ = settingsui.RunStandalone()
			return
		}
	}
	var releaseOnce sync.Once
	doRelease := func() { releaseOnce.Do(release) }
	defer doRelease()

	audit, err := logger.NewAudit()
	if err != nil {
		return
	}
	defer audit.Close()

	cfg, err := config.Load()
	if err != nil {
		return
	}
	var cfgPtr atomic.Pointer[model.Config]
	cfgPtr.Store(cfg)

	if exe, err := os.Executable(); err == nil {
		_ = autostart.Enable(exe)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tr := transport.NewLocal(cfg.ListenAddr, cfg.DeviceID)
	local := tr

	var reg *process.Registry
	reg = process.New(func(id string) {
		st := reg.State(id)
		ev := model.NewStateEvent(id, st, 0, "", "process exited")
		publishState(tr, &ev)
	})

	local.SetStateSource(func() []model.StateEvent {
		return snapshotEvents(cfgPtr.Load(), reg)
	})

	// 亮度控制器：启动时探测一次能力（笔记本 WMI / 台式机 Gamma 软件调光）。
	br := brightness.New()
	local.SetBrightnessSource(func() map[string]any {
		info := br.Get()
		return map[string]any{
			"value": info.Value, "supported": info.Supported,
			"mode": info.Mode, "note": info.Note,
		}
	})

	handler := func(cmd model.Command) *model.StateEvent {
		c := cfgPtr.Load()
		switch cmd.Type {
		case "start":
			e, found := findEntry(c, cmd.EntryID)
			if !found || !e.Enabled {
				return event(cmd, cmd.EntryID, model.StateError, 0, "entry not found or disabled")
			}
			// 启动前先探测系统：exe 若已在运行（手动打开或上次已启动），直接认领，
			// 避免重复启动单实例程序——第二个实例会把参数转给第一个后自行退出，
			// 表现为「一点打开就自动关闭」。
			if e.Kind == model.KindEXE {
				if pids := process.FindByPath(e.Path); len(pids) > 0 {
					reg.Adopt(e.ID, pids[0])
					audit.Write("adopted running id=%s pid=%d", e.ID, pids[0])
					return event(cmd, e.ID, model.StateRunning, pids[0], "已在运行，已接管")
				}
			}
			reg.Mark(e.ID, model.StateStarting, 0)
			pid, err := executor.Start(e, reg)
			if err != nil {
				reg.Mark(e.ID, model.StateError, 0)
				audit.Write("start failed id=%s err=%v", e.ID, err)
				return event(cmd, e.ID, model.StateError, 0, err.Error())
			}
			audit.Write("started id=%s pid=%d", e.ID, pid)
			return event(cmd, e.ID, model.StateRunning, pid, "")

		case "stop":
			e, found := findEntry(c, cmd.EntryID)
			if !found {
				return event(cmd, cmd.EntryID, model.StateError, 0, "entry not found")
			}
			reg.Mark(e.ID, model.StateStopping, 0)
			if err := reg.Stop(e.ID); err != nil {
				reg.Mark(e.ID, model.StateError, 0)
				audit.Write("stop failed id=%s err=%v", e.ID, err)
				return event(cmd, e.ID, model.StateError, 0, err.Error())
			}
			audit.Write("stopped id=%s", e.ID)
			return event(cmd, e.ID, model.StateStopped, 0, "")

		case "brightness":
			// 设置屏幕亮度：笔记本走 WMI 背光，台式机走 Gamma 软件调光。
			info, err := br.Set(cmd.Value)
			if err != nil {
				audit.Write("brightness set failed err=%v", err)
				return event(cmd, "__brightness__", model.StateError, 0, "亮度设置失败: "+err.Error())
			}
			audit.Write("brightness set to %d mode=%s", info.Value, info.Mode)
			// 返回 nil → 网关回 {"ok":true}；网页随后重新拉 /state 获取新亮度。
			return nil

		case "shutdown":
			// 三层防误操作：网页二次确认弹窗 → 网关校验 confirm → 这里再校验一次。
			// 就算有人绕过网关直接 POST 到 PC，也必须先带 confirm=true。
			if !cmd.Confirm {
				return event(cmd, shutdownEventID, model.StateError, 0, "关机命令缺少二次确认")
			}
			if err := shutdown.Schedule(shutdownGraceSeconds); err != nil {
				audit.Write("shutdown failed err=%v", err)
				return event(cmd, shutdownEventID, model.StateError, 0, "关机失败: "+err.Error())
			}
			audit.Write("shutdown scheduled in %ds", shutdownGraceSeconds)
			return event(cmd, shutdownEventID, model.StateStopping, 0,
				fmt.Sprintf("已计划关机，%d 秒后执行", shutdownGraceSeconds))

		case "query", "state", "ping":
			return nil

		default:
			return nil
		}
	}

	// 配置热重载：设置面板保存后自动生效
	go watchConfig(ctx, &cfgPtr, audit)

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ch
		cancel()
		_ = reg.CloseAll()
		_ = tr.Close()
		tray.Quit()
	}()

	tray.Run(func(menu *tray.Menu) {
		if err := tr.Start(ctx, cfg.DeviceID, handler, func(status string) {
			if status == "online" {
				tray.SetTooltip("远程启动器 · 手机填 " + netutil.PhoneAddress(cfgPtr.Load().ListenAddr))
			} else {
				tray.SetTooltip("远程启动器 · 离线")
			}
		}); err != nil {
			audit.Write("transport start failed: %v", err)
			tray.SetTooltip("远程启动器 · 端口被占用")
		}

		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			for {
				select {
				case <-menu.OpenSettings:
					if err := settingsui.RunUI(); err != nil {
						audit.Write("open settings failed: %v", err)
					}
				case <-menu.Restart:
					audit.Write("restart requested")
					cancel()
					_ = reg.CloseAll()
					_ = tr.Close()
					doRelease() // 先放开互斥，新进程才能成为主实例
					restartSelf()
					tray.Quit()
					return
				case <-menu.Quit:
					cancel()
					_ = reg.CloseAll()
					_ = tr.Close()
					return
				case <-ctx.Done():
					return
				}
			}
		}()
	}, func() {
		cancel()
		_ = reg.CloseAll()
		_ = tr.Close()
	})
}

// restartSelf 拉起一个新的自身进程（带 --restart），旧进程随后退出。
func restartSelf() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "--restart")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x00000008, // DETACHED_PROCESS：脱离父进程独立运行
	}
	_ = cmd.Start()
}

func watchConfig(ctx context.Context, cfgPtr *atomic.Pointer[model.Config], audit *logger.Audit) {
	var last time.Time
	p, err := config.Path()
	if err != nil {
		return
	}
	if fi, err := os.Stat(p); err == nil {
		last = fi.ModTime()
	}
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			fi, err := os.Stat(p)
			if err != nil || fi.ModTime().Equal(last) {
				continue
			}
			last = fi.ModTime()
			if nc, err := config.Load(); err == nil {
				cfgPtr.Store(nc)
				audit.Write("config reloaded")
			}
		}
	}
}

func snapshotEvents(c *model.Config, reg *process.Registry) []model.StateEvent {
	if c == nil {
		return []model.StateEvent{}
	}
	snap := reg.Snapshot()
	out := make([]model.StateEvent, 0, len(c.Entries))
	for _, e := range c.Entries {
		if !e.Enabled {
			continue
		}
		st := model.StateStopped
		pid := 0
		item, recorded := snap[e.ID]
		if recorded {
			st = item.State
			pid = item.PID
		}

		// 只有 exe 条目能按可执行文件路径探测；file/folder 由 rundll32 打开，
		// 无法可靠对应到具体进程，保持原逻辑。
		if e.Kind == model.KindEXE {
			pids := process.FindByPath(e.Path)
			if len(pids) > 0 {
				// 系统里确实在跑：显示运行中；若此前无记录或非托管进程，则认领并刷新 PID。
				if !recorded || item.External || st == model.StateStopped || st == model.StateUnknown || st == model.StateError {
					pid = pids[0]
					reg.Adopt(e.ID, pid)
					st = model.StateRunning
				}
			} else if recorded && item.External && (st == model.StateRunning || st == model.StateStarting) {
				// 认领的外部进程已退出：纠正为已停止，并清掉记录，避免残留 Running 挡住下次启动。
				reg.Clear(e.ID)
				st = model.StateStopped
				pid = 0
			}
		}
		out = append(out, model.NewEntryEvent(e, st, pid))
	}
	return out
}

func findEntry(c *model.Config, id string) (model.Entry, bool) {
	for _, e := range c.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return model.Entry{}, false
}

func event(cmd model.Command, id string, state model.State, pid int, msg string) *model.StateEvent {
	ev := model.NewStateEvent(id, state, pid, cmd.ReqID, msg)
	return &ev
}

func publishState(tr transport.Transport, ev *model.StateEvent) {
	if tr == nil || ev == nil {
		return
	}
	_ = tr.PublishState(*ev)
}
