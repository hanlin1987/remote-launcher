package tray

import (
	_ "embed"

	"github.com/getlantern/systray"
)

//go:embed tray.ico
var iconBytes []byte

type Menu struct {
	OpenSettings chan struct{}
	Restart      chan struct{}
	Quit         chan struct{}
}

func Run(onReady func(*Menu), onExit func()) {
	systray.Run(func() {
		systray.SetIcon(iconBytes)
		systray.SetTitle("Remote Launcher")
		systray.SetTooltip("远程启动器")

		m := &Menu{
			OpenSettings: make(chan struct{}, 1),
			Restart:      make(chan struct{}, 1),
			Quit:         make(chan struct{}),
		}
		settings := systray.AddMenuItem("设置", "打开设置面板")
		restart := systray.AddMenuItem("重新启动", "重启托盘程序（界面异常时点这个）")
		systray.AddSeparator()
		quit := systray.AddMenuItem("退出", "退出托盘程序")

		go func() {
			for {
				select {
				case <-settings.ClickedCh:
					select {
					case m.OpenSettings <- struct{}{}:
					default:
					}
				case <-restart.ClickedCh:
					select {
					case m.Restart <- struct{}{}:
					default:
					}
				case <-quit.ClickedCh:
					close(m.Quit)
					systray.Quit()
					return
				}
			}
		}()

		if onReady != nil {
			onReady(m)
		}
	}, onExit)
}

func SetTooltip(text string) {
	systray.SetTooltip(text)
}

func Quit() {
	systray.Quit()
}
