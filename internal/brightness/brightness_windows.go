//go:build windows

package brightness

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var errUnsupported = errors.New("brightness control not supported")

// ---------------------------------------------------------------- WMI（笔记本背光）

type wmiSetter struct{}

func newWmiSetter() *wmiSetter { return &wmiSetter{} }

// probe 用一条只读 WMI 查询判断是否存在背光接口。
// 台式机/虚拟机没有 WmiMonitorBrightness 类，这条命令会失败 → 回退 Gamma。
func (w *wmiSetter) probe() bool {
	out, err := runPS(`(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness -ErrorAction SilentlyContinue | Select-Object -First 1).CurrentBrightness`)
	return err == nil && strings.TrimSpace(out) != ""
}

func (w *wmiSetter) get() (int, error) {
	out, err := runPS(`(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness -ErrorAction SilentlyContinue | Select-Object -First 1).CurrentBrightness`)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, err
	}
	return v, nil
}

func (w *wmiSetter) set(v int) error {
	script := fmt.Sprintf(`$m = Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightnessMethods -ErrorAction SilentlyContinue; if ($m) { $m | ForEach-Object { $_.WmiSetBrightness(0, %d) } } else { exit 1 }`, v)
	_, err := runPS(script)
	return err
}

func (w *wmiSetter) note() string { return "笔记本背光（WMI）" }

// runPS 调用 PowerShell 执行 WMI 脚本，隐藏窗口，避免 GUI 程序弹黑框。
func runPS(script string) (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	out, err := cmd.Output()
	return string(out), err
}

// ---------------------------------------------------------------- Gamma Ramp（台式机软件调光）

type gammaSetter struct {
	gdi32   *syscall.LazyDLL
	user32  *syscall.LazyDLL
	getRamp *syscall.LazyProc
	setRamp *syscall.LazyProc
	getDC   *syscall.LazyProc
	relDC   *syscall.LazyProc
}

// gammaRamp 是 Windows GDI 的 3×256×16bit 颜色查找表。
type gammaRamp struct {
	Red   [256]uint16
	Green [256]uint16
	Blue  [256]uint16
}

func newGammaSetter() *gammaSetter {
	g := &gammaSetter{
		gdi32:  syscall.NewLazyDLL("gdi32.dll"),
		user32: syscall.NewLazyDLL("user32.dll"),
	}
	g.getRamp = g.gdi32.NewProc("GetDeviceGammaRamp")
	g.setRamp = g.gdi32.NewProc("SetDeviceGammaRamp")
	g.getDC = g.user32.NewProc("GetDC")
	g.relDC = g.user32.NewProc("ReleaseDC")
	return g
}

func (g *gammaSetter) probe() bool {
	if g.getRamp.Find() != nil || g.setRamp.Find() != nil || g.getDC.Find() != nil {
		return false
	}
	// 函数存在不代表可用：远程会话/无显示驱动的机器 GetDC(0) 拿不到有效 DC。
	// 实际读一次 ramp，成功才算支持。
	_, err := g.get()
	return err == nil
}

func (g *gammaSetter) withDC(fn func(hdc uintptr) bool) bool {
	hdc, _, _ := g.getDC.Call(0) // GetDC(0) = 整个屏幕
	if hdc == 0 {
		return false
	}
	defer g.relDC.Call(0, hdc)
	return fn(hdc)
}

func (g *gammaSetter) get() (int, error) {
	var v int
	ok := g.withDC(func(hdc uintptr) bool {
		var ramp gammaRamp
		r, _, _ := g.getRamp.Call(hdc, uintptr(unsafe.Pointer(&ramp)))
		if r == 0 {
			return false
		}
		v = brightnessFromRamp(&ramp)
		return true
	})
	if !ok {
		return 0, errors.New("GetDeviceGammaRamp failed")
	}
	return v, nil
}

func (g *gammaSetter) set(v int) error {
	ok := g.withDC(func(hdc uintptr) bool {
		var ramp gammaRamp
		applyCurve(&ramp, v)
		r, _, _ := g.setRamp.Call(hdc, uintptr(unsafe.Pointer(&ramp)))
		return r != 0
	})
	if !ok {
		return errors.New("SetDeviceGammaRamp failed")
	}
	return nil
}

func (g *gammaSetter) note() string { return "软件调光（Gamma，画面变暗不改背光）" }

// applyCurve 生成 gamma ramp：亮度 100 → 恒等（原亮度），亮度 0 → 大幅压暗。
// 用幂曲线 y = 255 * (x/255)^exp，exp 越大越暗，天然单调，符合 Windows 校验。
func applyCurve(r *gammaRamp, v int) {
	exp := 2.6 - (float64(v)/100.0)*2.25 // v=100→0.35(接近恒等), v=0→2.6(很暗)
	for i := 0; i < 256; i++ {
		x := float64(i) / 255.0
		val := uint16(255.0 * math.Pow(x, exp))
		r.Red[i] = val
		r.Green[i] = val
		r.Blue[i] = val
	}
}

// brightnessFromRamp 从 ramp 反推亮度：取中点 i=128 的值，线性映射到 0-100。
func brightnessFromRamp(r *gammaRamp) int {
	mid := int(r.Red[128])
	if mid <= 0 {
		return 0
	}
	if mid >= 128 {
		return 100
	}
	return (mid * 100) / 128
}
