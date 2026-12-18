// Package brightness 提供屏幕亮度读取/设置能力。
//
// 平台差异：
//   - 笔记本（有背光）：走 WMI WmiMonitorBrightnessMethods，真·调背光。
//   - 台式机（无背光）：回退到 GDI Gamma Ramp 软件调光（把画面调暗，不改背光）。
//
// 两种模式对外统一为 0-100 的百分比，调用方无需关心底层实现。
package brightness

// Info 描述当前亮度状态，随 /state 一起上报给网页/手机。
type Info struct {
	Value     int    `json:"value"`     // 当前亮度 0-100
	Supported bool   `json:"supported"` // 是否能调节
	Mode      string `json:"mode"`      // "wmi" | "gamma" | "none"
	Note      string `json:"note,omitempty"`
}

// Controller 在启动时探测一次能力，之后复用。
type Controller struct {
	mode string
	impl setter
}

type setter interface {
	get() (int, error)
	set(int) error
	note() string
}

// New 构造控制器并探测本机可用的亮度调节方式。
func New() *Controller {
	c := &Controller{mode: "none"}
	if s := newWmiSetter(); s != nil && s.probe() {
		c.impl = s
		c.mode = "wmi"
		return c
	}
	if s := newGammaSetter(); s != nil && s.probe() {
		c.impl = s
		c.mode = "gamma"
		return c
	}
	return c
}

// Mode 返回当前使用的模式。
func (c *Controller) Mode() string {
	if c == nil {
		return "none"
	}
	return c.mode
}

// Supported 是否支持亮度调节。
func (c *Controller) Supported() bool {
	return c != nil && c.impl != nil
}

// Get 读取当前亮度。
func (c *Controller) Get() Info {
	if c == nil || c.impl == nil {
		return Info{Value: 100, Supported: false, Mode: "none", Note: "本机不支持软件调节亮度"}
	}
	v, err := c.impl.get()
	if err != nil {
		v = 100
	}
	info := Info{Value: clamp(v), Supported: true, Mode: c.mode, Note: c.impl.note()}
	return info
}

// Set 设置亮度（0-100），返回设置后的状态。
func (c *Controller) Set(v int) (Info, error) {
	if c == nil || c.impl == nil {
		return c.Get(), errUnsupported
	}
	v = clamp(v)
	if err := c.impl.set(v); err != nil {
		return c.Get(), err
	}
	return Info{Value: v, Supported: true, Mode: c.mode, Note: c.impl.note()}, nil
}

func clamp(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
