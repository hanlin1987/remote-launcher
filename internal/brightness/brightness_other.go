//go:build !windows

package brightness

import "errors"

var errUnsupported = errors.New("brightness control requires windows")

// New 在非 Windows 平台返回不支持的控制器。
func New() *Controller { return &Controller{mode: "none"} }

func (c *Controller) Get() Info {
	return Info{Value: 100, Supported: false, Mode: "none", Note: "本机不支持软件调节亮度"}
}

func (c *Controller) Set(v int) (Info, error) { return c.Get(), errUnsupported }
