package settingsui

import (
	_ "embed"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"github.com/local/remote-launcher/internal/config"
	"github.com/local/remote-launcher/internal/iconutil"
	"github.com/local/remote-launcher/internal/model"
	"github.com/local/remote-launcher/internal/netutil"
)

// ---------------------------------------------------------------------------
// 配色：与安卓端 AppColors 完全一致（COLORREF = 0x00BBGGRR）
// ---------------------------------------------------------------------------
const (
	colBG        = win.COLORREF(0x001B130E) // #0E131B 页面底色
	colCard      = win.COLORREF(0x002F221A) // #1A222F 卡片
	colCardAlt   = win.COLORREF(0x003B2C22) // #222C3B 次级卡片 / 输入框
	colBorder    = win.COLORREF(0x0046352A) // #2A3546 描边
	colFieldLine = win.COLORREF(0x00644A3B) // #3B4A64 输入框描边（比卡片描边亮一档）
	colText      = win.COLORREF(0x00F7EEE9) // #E9EEF7 主文字
	colTextMut   = win.COLORREF(0x00AC988B) // #8B98AC 次要文字
	colAccent    = win.COLORREF(0x00FF7B3D) // #3D7BFF 主按钮
	colAccentDim = win.COLORREF(0x008C4A26) // #264A8C 选中/开关底
	colOnAccent  = win.COLORREF(0x00FFFFFF)
	colSuccess   = win.COLORREF(0x008CD63D) // #3DD68C
	colDanger    = win.COLORREF(0x006B6BFF) // #FF6B6B
	colWarning   = win.COLORREF(0x003BA2E9) // #E9A23B
	colWhite     = win.COLORREF(0x00FFFFFF)
)

// ---------------------------------------------------------------------------
// 布局：客户区 1120 x 840，固定窗口，避免拉伸后控件错位
// ---------------------------------------------------------------------------
const (
	winW = 1120
	winH = 840

	connX, connY, connW, connH = 24, 104, 1072, 138
	mainY, mainH              = 258, 558
	leftX, leftW              = 24, 440
	rightX, rightW            = 480, 616
)

const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabStop      = 0x00010000
	wsVScroll      = 0x00200000
	wsClipChildren = 0x02000000
	wsFixedWindow  = 0x00CA0000 // WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX
	esAutoHScroll  = 0x00000080
	esCenter       = 0x00000001
	esNumber       = 0x00002000
	bsOwnerDraw    = 0x0000000B

	wmSetText        = 0x000C
	wmGetText        = 0x000D
	wmGetTextLen     = 0x000E
	dtCenter         = 0x0825 // DT_CENTER | DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX
	dtLeft           = 0x0824 // DT_LEFT | DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX
	dtLeftEllipsis   = 0x8824
	psSolid          = 0
	patCopy          = 0x00F00021
	lbAddString      = 0x0180
	lbResetContent   = 0x0184
	lbGetCurSel      = 0x0188
	lbSetCurSel      = 0x0186
	lbnSelChange     = 1
	bnClicked        = 0
	diNormal         = 0x0003
	ecLeftMargin     = 0x0001
	ecRightMargin    = 0x0002
)

// ---------------------------------------------------------------------------
// 控件 ID
// ---------------------------------------------------------------------------
const (
	idList = 1000

	idPort     = 1100
	idFirewall = 1101
	idCopy     = 1102

	idEntryName = 1201
	idEntryPath = 1202
	idEntryArgs = 1203
	idEntryWork = 1204

	idKind0 = 1220
	idKind1 = 1221
	idKind2 = 1222

	idClose0 = 1230
	idClose1 = 1231
	idClose2 = 1232

	idHide    = 1240
	idConfirm = 1241
	idEnabled = 1242

	idBrowse    = 1250
	idIconPick  = 1260
	idIconClear = 1261

	idAdd    = 1300
	idUpdate = 1301
	idDelete = 1302
	idClear  = 1303
	idSave   = 1304
)

var (
	kindItems    = []string{"exe", "file", "folder"}
	kindDisplay  = []string{"程序 exe", "文件", "文件夹"}
	closeItems   = []string{"tree", "owned", "none"}
	closeDisplay = []string{"结束程序及子进程", "仅结束主程序", "不关闭"}
)

// ---------------------------------------------------------------------------
// 内嵌字体：和安卓端同一套 MiSans，保持单 exe
// ---------------------------------------------------------------------------

//go:embed fonts/MiSans-Regular.otf
var fontRegular []byte

//go:embed fonts/MiSans-Bold.otf
var fontBold []byte

var (
	wndProcCallback uintptr
	uiRunning       int32
	curHwnd         win.HWND
	ui              *uiState

	uiFont       win.HFONT // 正文
	fontTitle    win.HFONT // 窗口大标题
	fontBig      win.HFONT // 地址大字
	fontSection  win.HFONT // 卡片标题
	fontLabel    win.HFONT // 字段小标题
	fontHeavy    win.HFONT // 正文粗体
	fontCaption  win.HFONT // 说明文字
	fontSmall    win.HFONT // 徽章/胶囊
	fontFaceName = "Microsoft YaHei UI"
	fontHandles  []win.HANDLE

	hbrBG       win.HBRUSH
	hbrCard     win.HBRUSH
	hbrCardAlt  win.HBRUSH
	headerIcon  win.HICON

	windowClass = windows.StringToUTF16("RemoteLauncherSettingsWindow")
	windowTitle = windows.StringToUTF16("远程启动 · 设置面板")
	classEdit   = windows.StringToUTF16("Edit")
	classButton = windows.StringToUTF16("Button")
	classList   = windows.StringToUTF16("ListBox")

	procCreatePen           = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreatePen")
	procCreateSolidBrush    = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush")
	procPatBlt              = windows.NewLazySystemDLL("gdi32.dll").NewProc("PatBlt")
	procCreateRoundRectRgn  = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRoundRectRgn")
	procSetWindowRgn        = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowRgn")
	procGetDlgCtrlID        = windows.NewLazySystemDLL("user32.dll").NewProc("GetDlgCtrlID")
	procGetOpenFileName     = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")
	procSHBrowseForFolder   = windows.NewLazySystemDLL("shell32.dll").NewProc("SHBrowseForFolderW")
	procSHGetPathFromID     = windows.NewLazySystemDLL("shell32.dll").NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree       = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree")
	procCoInitializeEx      = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
	procDwmSetWindowAttr    = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

// ---------------------------------------------------------------------------
// GDI+ 抗锯齿：GDI 的 RoundRect 是硬边，圆角在高分屏上能看出阶梯。
// 这里用 GDI+ 的路径填充画圆角（坐标全是整数、多边形逼近圆角，
// 规避了 syscall 不能传浮点参数的 ABI 限制），出图是平滑的。
// ---------------------------------------------------------------------------
var (
	gdiplusDLL = windows.NewLazySystemDLL("gdiplus.dll")

	procGdiplusStartup       = gdiplusDLL.NewProc("GdiplusStartup")
	procGdipCreateFromHDC    = gdiplusDLL.NewProc("GdipCreateFromHDC")
	procGdipDeleteGraphics   = gdiplusDLL.NewProc("GdipDeleteGraphics")
	procGdipSetSmoothingMode = gdiplusDLL.NewProc("GdipSetSmoothingMode")
	procGdipCreatePath       = gdiplusDLL.NewProc("GdipCreatePath")
	procGdipDeletePath       = gdiplusDLL.NewProc("GdipDeletePath")
	procGdipAddPathPolygonI  = gdiplusDLL.NewProc("GdipAddPathPolygonI")
	procGdipFillPath         = gdiplusDLL.NewProc("GdipFillPath")
	procGdipCreateSolidFill  = gdiplusDLL.NewProc("GdipCreateSolidFill")
	procGdipDeleteBrush      = gdiplusDLL.NewProc("GdipDeleteBrush")

	gdipToken uintptr
	gdipOnce  sync.Once
)

// gdiplusStartupInput 对应 GdiplusStartupInput
type gdiplusStartupInput struct {
	Version                uint32
	DebugEventCallback     uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs  int32
}

func gdiplusStartup() bool {
	gdipOnce.Do(func() {
		in := gdiplusStartupInput{Version: 1}
		if st, _, _ := procGdiplusStartup.Call(
			uintptr(unsafe.Pointer(&gdipToken)), uintptr(unsafe.Pointer(&in)), 0); st != 0 {
			gdipToken = 0
		}
	})
	return gdipToken != 0
}

// openFileNameW 对应 Win32 OPENFILENAMEW
type openFileNameW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LPfnHook          uintptr
	LpTemplateName    *uint16
}

// browseInfoW 对应 Win32 BROWSEINFOW
type browseInfoW struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName uintptr
	LpszTitle      *uint16
	UlFlags        uint32
	LpfnCallback   uintptr
	LParam         uintptr
	IImage         int32
}

type uiState struct {
	cfg *model.Config

	list win.HWND
	port win.HWND

	entryName win.HWND
	entryPath win.HWND
	entryArgs win.HWND
	entryWork win.HWND

	iconData string // data:image/png;base64,...，为空表示默认火箭
	iconName string

	kindIdx   int
	closeIdx  int
	hideOn    bool
	confirmOn bool
	enabledOn bool
}

// ---------------------------------------------------------------------------
// 窗口入口
// ---------------------------------------------------------------------------

// RunUI 打开设置窗口（阻塞直到关闭）。已有设置窗口时只把它调到前台，不再新建。
func RunUI() error {
	if hwnd := win.FindWindow(&windowClass[0], nil); hwnd != 0 {
		bringToFrontHwnd(hwnd)
		return nil
	}
	if !atomic.CompareAndSwapInt32(&uiRunning, 0, 1) {
		if hwnd := win.FindWindow(&windowClass[0], nil); hwnd != 0 {
			bringToFrontHwnd(hwnd)
		}
		return nil
	}
	defer atomic.StoreInt32(&uiRunning, 0)
	return runWindow()
}

func bringToFrontHwnd(hwnd win.HWND) {
	if win.IsIconic(hwnd) {
		win.ShowWindow(hwnd, 9) // SW_RESTORE
	}
	if !win.IsWindowVisible(hwnd) {
		win.ShowWindow(hwnd, 5) // SW_SHOW
	}
	win.SetForegroundWindow(hwnd)
	win.BringWindowToTop(hwnd)
}

// bringToFront 把已存在的设置窗口恢复并置顶。
func bringToFront() {
	if hwnd := win.FindWindow(&windowClass[0], nil); hwnd != 0 {
		bringToFrontHwnd(hwnd)
	}
}

// RunStandalone 供第二个实例调用：本进程只显示设置窗口。
func RunStandalone() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return RunUI()
}

func runWindow() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ui = &uiState{cfg: cfg, hideOn: true, enabledOn: true}

	if !initUIResources() {
		return errors.New("窗口类注册失败（RegisterClassEx）")
	}

	hInst := win.GetModuleHandle(nil)
	rect := win.RECT{Right: winW, Bottom: winH}
	style := uint32(wsFixedWindow | wsClipChildren)
	win.AdjustWindowRect(&rect, style, false)

	hwnd := win.CreateWindowEx(
		0,
		&windowClass[0],
		&windowTitle[0],
		style,
		100, 32,
		rect.Right-rect.Left, rect.Bottom-rect.Top,
		0, 0, hInst, nil,
	)
	if hwnd == 0 {
		return errors.New("CreateWindowEx failed")
	}
	if headerIcon != 0 {
		win.SendMessage(hwnd, win.WM_SETICON, 0, uintptr(headerIcon))
		win.SendMessage(hwnd, win.WM_SETICON, 1, uintptr(headerIcon))
	}
	applyDarkTitleBar(hwnd)
	createControls(hwnd)
	applyFont(hwnd)
	curHwnd = hwnd
	win.ShowWindow(hwnd, 5)
	win.UpdateWindow(hwnd)
	win.SetForegroundWindow(hwnd)

	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
	curHwnd = 0
	return nil
}

func wndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win.WM_ERASEBKGND:
		return 1

	case win.WM_PAINT:
		paintAll(hwnd)
		return 0

	case win.WM_MEASUREITEM:
		m := (*win.MEASUREITEMSTRUCT)(unsafe.Pointer(lParam))
		m.ItemHeight = 64
		return 1

	case win.WM_DRAWITEM:
		d := (*win.DRAWITEMSTRUCT)(unsafe.Pointer(lParam))
		if d.CtlID == uint32(idList) {
			drawListItem(d)
		} else {
			drawButton(d)
		}
		return 1

	case win.WM_CTLCOLOREDIT:
		// 输入框底色与卡片同色：原生控件是方的，只能靠同色把四角藏起来，
		// 再由父窗口画抗锯齿圆角描边（以前用 SetWindowRgn 裁圆角，边缘是锯齿）
		hdc := win.HDC(wParam)
		win.SetBkColor(hdc, colCard)
		win.SetTextColor(hdc, colText)
		return uintptr(unsafe.Pointer(hbrCard))

	case win.WM_CTLCOLORLISTBOX:
		hdc := win.HDC(wParam)
		win.SetBkColor(hdc, colCard)
		win.SetTextColor(hdc, colText)
		return uintptr(unsafe.Pointer(hbrCard))

	case win.WM_CTLCOLORBTN:
		return uintptr(unsafe.Pointer(hbrCardAlt))

	case win.WM_CTLCOLORSTATIC:
		hdc := win.HDC(wParam)
		win.SetBkMode(hdc, win.TRANSPARENT)
		win.SetTextColor(hdc, colTextMut)
		return uintptr(unsafe.Pointer(hbrBG))

	case win.WM_COMMAND:
		id := int(wParam & 0xffff)
		code := int(wParam >> 16)
		switch {
		case id == idList && code == lbnSelChange:
			loadForm()
			win.InvalidateRect(ui.list, nil, true)
		case code == bnClicked:
			handleClick(hwnd, id)
		}
		return 0

	case win.WM_CLOSE:
		win.DestroyWindow(hwnd)
		return 0

	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

// ---------------------------------------------------------------------------
// 绘制：窗口背景、卡片、头部状态、所有文字
// ---------------------------------------------------------------------------

func paintAll(hwnd win.HWND) {
	var ps win.PAINTSTRUCT
	hdc := win.BeginPaint(hwnd, &ps)
	defer win.EndPaint(hwnd, &ps)

	var rc win.RECT
	win.GetClientRect(hwnd, &rc)

	// 底色：整块填满。之前用圆角画，窗口四角会漏出桌面/黑边
	fillRect(hdc, rc, colBG)

	// 头部：图标 + 大标题 + 副标题 + 状态胶囊
	drawHeaderIcon(hdc)
	drawText(hdc, "远程启动服务端", 82, 22, 420, 32, colText, fontTitle, dtLeft)
	drawText(hdc, "局域网远程启动 · 设置面板", 82, 54, 420, 22, colTextMut, fontCaption, dtLeft)
	drawPill(hdc, 836, 30, 140, 32,
		blend(colSuccess, colBG, 0.12), blend(colSuccess, colBG, 0.34),
		true, colSuccess, colSuccess, "服务运行中")
	drawPill(hdc, 986, 30, 110, 32,
		colCardAlt, colBorder, false, 0, colTextMut,
		":"+netutil.ListenPort(ui.cfg.ListenAddr))

	// 三张卡片
	drawCard(hdc, connX, connY, connW, connH, "手机要填的地址")
	drawCard(hdc, leftX, mainY, leftW, mainH, "启动条目")
	drawCard(hdc, rightX, mainY, rightW, mainH, "条目编辑")

	// 连接设置卡片内容
	drawText(hdc, netutil.PhoneAddress(ui.cfg.ListenAddr), 48, 146, 490, 34, colAccent, fontBig, dtLeft)
	drawText(hdc, "在手机 App 中「添加电脑」时填入这个地址", 48, 184, 490, 20, colTextMut, fontCaption, dtLeft)
	drawText(hdc, "本机局域网 IP："+lanIP()+"   ·   手机与电脑连同一 WiFi 即可使用",
		48, 212, 800, 20, colTextMut, fontCaption, dtLeft|0x8000)
	// 端口标签与输入框对齐居中
	drawText(hdc, "监听端口", 920, 126, 152, 18, colTextMut, fontLabel, dtCenter)

	// 启动条目卡片：右上角计数
	cnt := fmt.Sprintf("%d 个条目", len(ui.cfg.Entries))
	drawText(hdc, cnt, 360, 276, 80, 20, colTextMut, fontSmall, 0x0825)
	drawText(hdc, "点击条目载入右侧表单 · 新增/更新/删除会立即保存",
		44, 790, 400, 20, colTextMut, fontCaption, dtLeft|0x8000)

	// 条目编辑卡片：字段标签
	drawText(hdc, "名称", 504, 310, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "程序 / 文件路径", 504, 376, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "启动参数（可留空）", 504, 442, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "类型", 504, 508, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "手机上再点一次运行中的图标", 504, 574, 400, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "启动选项", 504, 640, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, "手机显示图标", 504, 706, 300, 20, colTextMut, fontLabel, dtLeft)
	drawText(hdc, iconInfoText(), 504, 726, 568, 20, colTextMut, fontCaption, dtLeftEllipsis)

	// 分段切换的底槽
	fillRound(hdc, 504, 528, 568, 38, 12, colCardAlt, colBorder)
	fillRound(hdc, 504, 594, 568, 38, 12, colCardAlt, colBorder)

	// 输入框 / 列表圆角描边（聚焦时高亮蓝色）
	for _, h := range []win.HWND{ui.port, ui.entryName, ui.entryPath, ui.entryArgs} {
		drawControlOutline(hwnd, hdc, h)
	}
}

func drawHeaderIcon(hdc win.HDC) {
	if headerIcon != 0 {
		win.DrawIconEx(hdc, 24, 26, headerIcon, 44, 44, 0, 0, diNormal)
		return
	}
	fillRound(hdc, 24, 26, 44, 44, 12, colAccent, colAccent)
	drawText(hdc, "R", 24, 26, 44, 44, colOnAccent, fontTitle, dtCenter)
}

func drawCard(hdc win.HDC, x, y, w, h int32, title string) {
	fillRound(hdc, x, y, w, h, 16, colCard, colBorder)
	// 标题左侧的蓝色小竖条
	fillRound(hdc, x+22, y+18, 3, 14, 2, colAccent, colAccent)
	drawText(hdc, title, x+34, y+14, w-56, 24, colTextMut, fontLabel, dtLeft)
}

func drawPill(hdc win.HDC, x, y, w, h int32, bg, br win.COLORREF, dot bool, dotColor, fg win.COLORREF, text string) {
	fillRound(hdc, x, y, w, h, h/2, bg, br)
	if dot {
		drawDot(hdc, x+16, y+h/2, 4, dotColor)
		drawText(hdc, text, x+28, y, w-32, h, fg, fontSmall, dtLeft)
	} else {
		drawText(hdc, text, x, y, w, h, fg, fontSmall, dtCenter)
	}
}

// drawControlOutline 在原生控件外侧 1px 画抗锯齿圆角底 + 描边，聚焦时描边变蓝。
// 原生 Edit 是方形窗口，靠 SetWindowRgn 裁圆角边缘一定是锯齿；
// 这里让控件自己刷与圆角底同色的背景，方形四角就融进圆角里，只剩外面那圈平滑的边。
func drawControlOutline(parent win.HWND, hdc win.HDC, h win.HWND) {
	if h == 0 {
		return
	}
	var wr win.RECT
	if !win.GetWindowRect(h, &wr) {
		return
	}
	pt := win.POINT{X: wr.Left, Y: wr.Top}
	win.ScreenToClient(parent, &pt)
	pt2 := win.POINT{X: wr.Right, Y: wr.Bottom}
	win.ScreenToClient(parent, &pt2)

	// 控件内部刷的是卡片同色，四角天然看不见；边框画在控件外侧 2px，
	// 用 GDI+ 抗锯齿画环，比 SetWindowRgn 裁出来的锯齿边干净得多
	border := colFieldLine
	if win.GetFocus() == h {
		border = colAccent
	}
	strokeRound(hdc, pt.X-2, pt.Y-2, pt2.X-pt.X+4, pt2.Y-pt.Y+4, 11, 2, border)
}

// drawListItem 把 ListBox 的每一行画成安卓风格的卡片条目。
func drawListItem(d *win.DRAWITEMSTRUCT) {
	idx := int(d.ItemID)
	if idx < 0 || idx >= len(ui.cfg.Entries) {
		return
	}
	e := ui.cfg.Entries[idx]
	rc := d.RcItem
	// 先把整行刷成列表底色，圆角之外的方形残影就没了
	fillRect(d.HDC, rc, colCard)

	x0, y0 := rc.Left+2, rc.Top+3
	x1, y1 := rc.Right-2, rc.Bottom-3
	// ODS_SELECTED 在某些情况下拿不到（用 LB_SETCURSEL 改选中时不会带这个标志），
	// 再向控件问一次当前选中项，双保险
	selected := d.ItemState&win.ODS_SELECTED != 0
	if !selected {
		selected = int(win.SendMessage(ui.list, lbGetCurSel, 0, 0)) == idx
	}

	bg, br := colCardAlt, colCardAlt
	if selected {
		// 选中态要一眼看得出来：明显偏蓝的底 + 蓝色描边 + 左侧竖条
		bg = blend(colAccent, colCardAlt, 0.42)
		br = colAccent
	}
	fillRound(d.HDC, x0, y0, x1-x0, y1-y0, 12, bg, br)
	if selected {
		fillRound(d.HDC, x0+9, y0+14, 3, (y1-y0)-28, 2, colAccent, colAccent)
	}

	// 左侧方形图标：显示名称首字符
	iconBg := colAccentDim
	if !e.Enabled {
		iconBg = colBorder
	}
	iconX := x0 + 10
	if selected {
		iconX = x0 + 16
	}
	iy := y0 + ((y1 - y0) - 36) / 2
	fillRound(d.HDC, iconX, iy, 36, 36, 10, iconBg, iconBg)
	first := "•"
	for _, r := range e.Name {
		first = string(r)
		break
	}
	drawText(d.HDC, first, iconX, iy, 36, 36, colWhite, fontHeavy, dtCenter)

	// 名称 / 路径
	nameColor := colText
	if selected {
		nameColor = colWhite
	}
	textX := iconX + 46
	textW := x1 - textX - 84
	drawText(d.HDC, e.Name, textX, y0+8, textW, 22, nameColor, fontHeavy, dtLeftEllipsis)
	drawText(d.HDC, e.Path, textX, y0+30, textW, 20, colTextMut, fontCaption, dtLeftEllipsis)

	// 右侧类型徽章
	badge := "EXE"
	switch e.Kind {
	case "file":
		badge = "文件"
	case "folder":
		badge = "文件夹"
	}
	bx := x1 - 68
	by := y0 + ((y1 - y0) - 22) / 2
	fillRound(d.HDC, bx, by, 60, 22, 11, blend(colAccentDim, colCard, 0.45), colBorder)
	drawText(d.HDC, badge, bx, by, 60, 22, colTextMut, fontSmall, dtCenter)
}

// ---------------------------------------------------------------------------
// 自绘按钮：主 / 次 / 危险 / 分段 / 开关
// ---------------------------------------------------------------------------

type btnStyle int

const (
	styPrimary btnStyle = iota
	stySecondary
	styDanger
	stySegment
	styToggle
)

func buttonStyle(id int) btnStyle {
	switch id {
	case idSave, idCopy, idAdd:
		return styPrimary
	case idDelete:
		return styDanger
	case idKind0, idKind1, idKind2, idClose0, idClose1, idClose2:
		return stySegment
	case idHide, idConfirm, idEnabled:
		return styToggle
	default:
		return stySecondary
	}
}

func buttonText(id int) string {
	switch id {
	case idBrowse:
		return "浏览..."
	case idIconPick:
		return "选择图标..."
	case idIconClear:
		return "恢复默认图标"
	case idAdd:
		return "新增"
	case idUpdate:
		return "更新"
	case idDelete:
		return "删除"
	case idClear:
		return "清空"
	case idSave:
		return "保存端口"
	case idCopy:
		return "复制地址"
	case idFirewall:
		return "放行防火墙"
	case idKind0, idKind1, idKind2:
		return kindDisplay[id-idKind0]
	case idClose0, idClose1, idClose2:
		return closeDisplay[id-idClose0]
	case idHide:
		return "静默启动"
	case idConfirm:
		return "需手机确认"
	case idEnabled:
		return "启用条目"
	}
	return ""
}

func toggleOn(id int) bool {
	switch id {
	case idHide:
		return ui.hideOn
	case idConfirm:
		return ui.confirmOn
	case idEnabled:
		return ui.enabledOn
	}
	return false
}

func segmentOn(id int) bool {
	if id >= idKind0 && id <= idKind2 {
		return id == idKind0+ui.kindIdx
	}
	if id >= idClose0 && id <= idClose2 {
		return id == idClose0+ui.closeIdx
	}
	return false
}

func drawButton(d *win.DRAWITEMSTRUCT) {
	id := int(d.CtlID)
	sty := buttonStyle(id)
	rc := d.RcItem
	h := rc.Bottom - rc.Top

	bg, fg, br := colCardAlt, colText, colBorder
	radius := int32(11)
	flags := uint32(dtCenter)
	text := buttonText(id)

	// 按钮是独立子窗口，底色由 WM_CTLCOLORBTN 刷成卡片色；
	// 圆角外面那几像素如果不清掉，就会在圆角背后留下一个方形轮廓。
	container := colCard
	if sty == stySegment {
		container = colCardAlt // 分段按钮坐在深色底槽里
	}
	fillRect(d.HDC, rc, container)

	switch sty {
	case styPrimary:
		bg, fg, br = colAccent, colOnAccent, colAccent
	case styDanger:
		bg, fg, br = colCardAlt, colDanger, blend(colDanger, colCard, 0.45)
	case stySegment:
		radius = 9
		if segmentOn(id) {
			bg, fg, br = colAccent, colOnAccent, colAccent
		} else {
			bg, fg, br = colCardAlt, colTextMut, colCardAlt
		}
	case styToggle:
		radius = h / 2
		flags = dtLeft
		if toggleOn(id) {
			// 开着：偏亮主色 + 主色描边；关着：比卡片更深的凹槽，两个状态一眼能分清
			bg, fg, br = blend(colAccent, colCard, 0.78), colOnAccent, colAccent
		} else {
			bg, fg, br = blend(colBG, colCard, 0.65), colTextMut, colBorder
		}
	}

	if d.ItemState&win.ODS_SELECTED != 0 {
		bg = darken(bg)
	}

	fillRound(d.HDC, rc.Left, rc.Top, rc.Right-rc.Left, rc.Bottom-rc.Top, radius, bg, br)

	textRc := rc
	if sty == styToggle {
		dotColor := colTextMut
		if toggleOn(id) {
			dotColor = colSuccess
		}
		drawDot(d.HDC, rc.Left+15, rc.Top+h/2, 4, dotColor)
		textRc.Left += 27
	}
	drawText(d.HDC, text, textRc.Left, textRc.Top, textRc.Right-textRc.Left,
		textRc.Bottom-textRc.Top, fg, fontHeavy, flags)
}

// ---------------------------------------------------------------------------
// 控件创建
// ---------------------------------------------------------------------------

func createControls(parent win.HWND) {
	edit := func(id int, x, y, w, h int32) win.HWND {
		hw := createControl(&classEdit[0], "", wsTabStop|esAutoHScroll, x, y, w, h, parent, id)
		setEditMargins(hw)
		return hw
	}
	button := func(id int, x, y, w, h int32) win.HWND {
		return createControl(&classButton[0], "", wsTabStop|bsOwnerDraw, x, y, w, h, parent, id)
	}

	// —— 连接设置卡片 ——
	// 端口：数字用 ES_CENTER 居中显示，ES_NUMBER 挡掉非数字输入
	ui.port = createControl(&classEdit[0], "", wsTabStop|esCenter|esNumber, 920, 148, 152, 40, parent, idPort)
	win.SendMessage(ui.port, win.EM_SETMARGINS, ecLeftMargin|ecRightMargin, 0)
	setText(ui.port, netutil.ListenPort(ui.cfg.ListenAddr))
	button(idCopy, 560, 148, 150, 42)
	button(idFirewall, 720, 148, 160, 42)

	// —— 启动条目卡片 ——
	ui.list = win.CreateWindowEx(
		0,
		&classList[0],
		nil,
		wsChild|wsVisible|wsTabStop|win.LBS_NOTIFY|win.LBS_HASSTRINGS|win.LBS_OWNERDRAWFIXED|wsVScroll,
		44, 312, 400, 410,
		parent, win.HMENU(idList), win.GetModuleHandle(nil), nil,
	)

	button(idAdd, 44, 736, 94, 44)
	button(idUpdate, 146, 736, 94, 44)
	button(idDelete, 248, 736, 94, 44)
	button(idClear, 350, 736, 94, 44)

	// —— 条目编辑卡片 ——
	// 「保存端口」跟在端口输入框下面，放到它该在的连接设置卡片里
	button(idSave, 920, 196, 152, 34)

	ui.entryName = edit(idEntryName, 504, 330, 568, 38)
	ui.entryPath = edit(idEntryPath, 504, 396, 436, 38)
	ui.entryArgs = edit(idEntryArgs, 504, 462, 568, 38)
	button(idBrowse, 950, 394, 122, 42)

	button(idKind0, 508, 530, 184, 34)
	button(idKind1, 696, 530, 184, 34)
	button(idKind2, 884, 530, 184, 34)

	button(idClose0, 508, 596, 184, 34)
	button(idClose1, 696, 596, 184, 34)
	button(idClose2, 884, 596, 184, 34)

	// 三个开关等距：504 / 696 / 888，左右都与上方分段条对齐（504~1072）
	button(idHide, 504, 660, 184, 38)
	button(idConfirm, 696, 660, 184, 38)
	button(idEnabled, 888, 660, 184, 38)

	button(idIconPick, 504, 752, 278, 40)
	button(idIconClear, 794, 752, 278, 40)

	// 工作目录：浏览时自动填写，无需显示
	ui.entryWork = win.CreateWindowEx(
		0,
		&classEdit[0],
		nil,
		wsChild,
		0, 0, 0, 0,
		parent, win.HMENU(uintptr(idEntryWork)), win.GetModuleHandle(nil), nil,
	)

	refreshList()
}

func createControl(class *uint16, text string, style uint32, x, y, w, h int32, parent win.HWND, id int) win.HWND {
	var textPtr *uint16
	if text != "" {
		textPtr = windows.StringToUTF16Ptr(text)
	}
	return win.CreateWindowEx(
		0,
		class,
		textPtr,
		wsChild|wsVisible|style,
		x, y, w, h,
		parent, win.HMENU(uintptr(id)), win.GetModuleHandle(nil), nil,
	)
}

func setEditMargins(h win.HWND) {
	if h == 0 {
		return
	}
	win.SendMessage(h, win.EM_SETMARGINS, ecLeftMargin|ecRightMargin, uintptr(10|(10<<16)))
}

func roundControl(h win.HWND, radius int32) {
	if h == 0 {
		return
	}
	var rc win.RECT
	win.GetClientRect(h, &rc)
	r, _, _ := procCreateRoundRectRgn.Call(
		0, 0, uintptr(rc.Right), uintptr(rc.Bottom), uintptr(radius*2), uintptr(radius*2))
	if r != 0 {
		procSetWindowRgn.Call(uintptr(h), r, 1)
	}
}

func applyFont(parent win.HWND) {
	if uiFont == 0 {
		return
	}
	for _, h := range []win.HWND{
		ui.list, ui.port, ui.entryName, ui.entryPath, ui.entryArgs, ui.entryWork,
	} {
		win.SendMessage(h, win.WM_SETFONT, uintptr(uiFont), 1)
	}
}

// ---------------------------------------------------------------------------
// 状态与表单
// ---------------------------------------------------------------------------

func lanIP() string {
	ip := netutil.LANAddress()
	if ip == "" {
		return "未检测到（请检查网卡）"
	}
	return ip
}

func iconInfoText() string {
	if ui.iconData == "" {
		return "当前：默认火箭图标 · 手机端显示内置图标"
	}
	return "当前：" + ui.iconName + " · 已缩放为 128×128 同步到手机"
}

func refreshList() {
	win.SendMessage(ui.list, lbResetContent, 0, 0)
	for _, e := range ui.cfg.Entries {
		win.SendMessage(ui.list, lbAddString, 0,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(e.Name))))
	}
	win.SendMessage(ui.list, win.LB_SETITEMHEIGHT, 0, 64)
	if curHwnd != 0 {
		win.InvalidateRect(curHwnd, nil, true)
	}
}

func loadForm() {
	idx := int(win.SendMessage(ui.list, lbGetCurSel, 0, 0))
	if idx < 0 || idx >= len(ui.cfg.Entries) {
		return
	}
	e := ui.cfg.Entries[idx]
	setText(ui.entryName, e.Name)
	setText(ui.entryPath, e.Path)
	setText(ui.entryArgs, strings.Join(e.Args, " "))
	setText(ui.entryWork, e.WorkDir)
	ui.kindIdx = indexIn(kindItems, string(e.Kind))
	ui.closeIdx = indexIn(closeItems, string(e.ClosePolicy))
	ui.hideOn = e.HideWindow
	ui.confirmOn = e.RequireConfirm
	ui.enabledOn = e.Enabled
	if strings.HasPrefix(e.Icon, "data:image/") {
		ui.iconData = e.Icon
		ui.iconName = e.IconName
		if ui.iconName == "" {
			ui.iconName = "自定义图标"
		}
	} else {
		ui.iconData = ""
		ui.iconName = ""
	}
	refreshIconInfo()
	refreshToggleButtons()
}

func clearForm() {
	setText(ui.entryName, "")
	setText(ui.entryPath, "")
	setText(ui.entryArgs, "")
	setText(ui.entryWork, "")
	ui.kindIdx = 0
	ui.closeIdx = 0
	ui.hideOn = true
	ui.confirmOn = false
	ui.enabledOn = true
	ui.iconData = ""
	ui.iconName = ""
	refreshIconInfo()
	refreshToggleButtons()
}

func refreshIconInfo() {
	if curHwnd != 0 {
		win.InvalidateRect(curHwnd, nil, true)
	}
}

func refreshToggleButtons() {
	if curHwnd == 0 {
		return
	}
	for _, id := range []int{
		idKind0, idKind1, idKind2,
		idClose0, idClose1, idClose2,
		idHide, idConfirm, idEnabled,
	} {
		repaint(curHwnd, id)
	}
}

func handleClick(hwnd win.HWND, id int) {
	switch {
	case id >= idKind0 && id <= idKind2:
		ui.kindIdx = id - idKind0
		refreshToggleButtons()
	case id >= idClose0 && id <= idClose2:
		ui.closeIdx = id - idClose0
		refreshToggleButtons()
	case id == idHide:
		ui.hideOn = !ui.hideOn
		refreshToggleButtons()
	case id == idConfirm:
		ui.confirmOn = !ui.confirmOn
		refreshToggleButtons()
	case id == idEnabled:
		ui.enabledOn = !ui.enabledOn
		refreshToggleButtons()
	case id == idBrowse:
		browseAndFill(hwnd)
	case id == idIconPick:
		browseIcon(hwnd)
	case id == idIconClear:
		ui.iconData = ""
		ui.iconName = ""
		refreshIconInfo()
	case id == idAdd:
		addEntry(hwnd)
	case id == idUpdate:
		updateEntry(hwnd)
	case id == idDelete:
		deleteEntry(hwnd)
	case id == idClear:
		clearForm()
	case id == idSave:
		saveConfig(hwnd)
	case id == idCopy:
		copyPhoneAddress(hwnd)
	case id == idFirewall:
		allowFirewall(hwnd)
	}
}

func repaint(hwnd win.HWND, id int) {
	win.InvalidateRect(win.GetDlgItem(hwnd, int32(id)), nil, true)
}

// ---------------------------------------------------------------------------
// 文件 / 图标选择
// ---------------------------------------------------------------------------

// autoIconSuffix 标记图标来自 exe 自动提取，便于换路径时自动更新。
const autoIconSuffix = "（自动）"

func browseAndFill(hwnd win.HWND) {
	var selected string
	if kindItems[ui.kindIdx] == "folder" {
		selected = browseForFolder(hwnd)
	} else {
		selected = browseForFile(hwnd)
	}
	if selected == "" {
		return
	}
	setText(ui.entryPath, selected)
	if strings.TrimSpace(getText(ui.entryName)) == "" {
		base := filepath.Base(selected)
		if ext := filepath.Ext(base); ext != "" && strings.EqualFold(ext, ".exe") {
			base = strings.TrimSuffix(base, ext)
		}
		setText(ui.entryName, base)
	}
	if strings.TrimSpace(getText(ui.entryWork)) == "" && kindItems[ui.kindIdx] != "folder" {
		setText(ui.entryWork, filepath.Dir(selected))
	}

	// exe 文件默认使用程序自带图标。用户手动挑选过图标时保留手动选择；
	// 当前是默认图标或之前自动提取的图标时，随新选择更新。
	if strings.EqualFold(filepath.Ext(selected), ".exe") &&
		(ui.iconData == "" || strings.HasSuffix(ui.iconName, autoIconSuffix)) {
		dataURL, err := iconutil.FromExecutable(selected)
		if err == nil {
			ui.iconData = dataURL
			ui.iconName = filepath.Base(selected) + autoIconSuffix
		}
		refreshIconInfo()
	}
}

func browseIcon(hwnd win.HWND) {
	var buf [32768]uint16
	filter := utf16FromString(
		"图片 (*.png;*.jpg;*.jpeg;*.ico;*.gif;*.bmp;*.webp)\x00" +
			"*.png;*.jpg;*.jpeg;*.ico;*.gif;*.bmp;*.webp\x00所有文件 (*.*)\x00*.*\x00\x00",
	)
	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   uintptr(hwnd),
		LpstrFilter: &filter[0],
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  windows.StringToUTF16Ptr("选择手机端显示的图标（PNG / JPG / ICO）"),
		Flags:       0x00080000 | 0x00000800 | 0x00000004,
	}
	r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return
	}
	path := windows.UTF16ToString(buf[:])
	dataURL, err := iconutil.ToDataURL(path)
	if err != nil {
		messageBox(hwnd, "图标读取失败", err.Error())
		return
	}
	ui.iconData = dataURL
	ui.iconName = filepath.Base(path)
	refreshIconInfo()
}

func utf16FromString(s string) []uint16 {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return []uint16{0}
	}
	return u16
}

func browseForFile(parent win.HWND) string {
	var buf [32768]uint16
	filter := utf16FromString("程序 (*.exe)\x00*.exe\x00所有文件 (*.*)\x00*.*\x00\x00")
	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   uintptr(parent),
		LpstrFilter: &filter[0],
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  windows.StringToUTF16Ptr("选择要远程启动的程序或文件"),
		Flags:       0x00080000 | 0x00000800 | 0x00000004,
	}
	r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

func browseForFolder(parent win.HWND) string {
	procCoInitializeEx.Call(0, 2)
	var buf [1024]uint16
	bi := browseInfoW{
		HwndOwner: uintptr(parent),
		LpszTitle: windows.StringToUTF16Ptr("选择要在电脑上打开的文件夹"),
		UlFlags:   0x0001 | 0x0040,
	}
	pidl, _, _ := procSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	ok, _, _ := procSHGetPathFromID.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	procCoTaskMemFree.Call(pidl)
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// ---------------------------------------------------------------------------
// 条目增删改 / 保存
// ---------------------------------------------------------------------------

func formEntry(existingID string) (*model.Entry, error) {
	name := strings.TrimSpace(getText(ui.entryName))
	path := strings.TrimSpace(getText(ui.entryPath))
	if name == "" {
		return nil, errors.New("请填写名称（点「浏览...」选择文件后会自动填）")
	}
	if path == "" {
		return nil, errors.New("请点「浏览...」选择要启动的文件或文件夹")
	}
	id := existingID
	if id == "" {
		id = fmt.Sprintf("tool_%d", time.Now().UnixNano())
	}
	return &model.Entry{
		ID:             id,
		Name:           name,
		Icon:           iconValue(),
		IconName:       ui.iconName,
		Kind:           model.EntryKind(kindItems[ui.kindIdx]),
		Path:           path,
		Args:           strings.Fields(getText(ui.entryArgs)),
		WorkDir:        strings.TrimSpace(getText(ui.entryWork)),
		HideWindow:     ui.hideOn,
		RequireConfirm: ui.confirmOn,
		ClosePolicy:    model.ClosePolicy(closeItems[ui.closeIdx]),
		Enabled:        ui.enabledOn,
	}, nil
}

func iconValue() string {
	if ui != nil && strings.HasPrefix(ui.iconData, "data:image/") {
		return ui.iconData
	}
	return "桌面11.svg"
}

// persistEntries 把条目改动立即落盘，托盘会在 2 秒内热重载。
// 早期的做法是「先改内存，再按保存配置」，一旦忘了按保存、或保存时
// 表单被清空，就会整批丢失，表现就是「加了两三个只存下一个」。
func persistEntries(hwnd win.HWND) bool {
	if err := config.Save(ui.cfg); err != nil {
		messageBox(hwnd, "保存失败", err.Error())
		return false
	}
	refreshList()
	return true
}

func addEntry(hwnd win.HWND) {
	e, err := formEntry("")
	if err != nil {
		messageBox(hwnd, "无法新增", err.Error())
		return
	}
	ui.cfg.Entries = append(ui.cfg.Entries, *e)
	if !persistEntries(hwnd) {
		// 落盘失败就回滚，保持界面与磁盘一致
		ui.cfg.Entries = ui.cfg.Entries[:len(ui.cfg.Entries)-1]
		refreshList()
		return
	}
	// 选中刚添加的条目，方便继续核对
	win.SendMessage(ui.list, lbSetCurSel, uintptr(len(ui.cfg.Entries)-1), 0)
	clearForm()
}

func updateEntry(hwnd win.HWND) {
	idx := int(win.SendMessage(ui.list, lbGetCurSel, 0, 0))
	if idx < 0 || idx >= len(ui.cfg.Entries) {
		messageBox(hwnd, "无法更新", "请先在左侧选择一个条目")
		return
	}
	e, err := formEntry(ui.cfg.Entries[idx].ID)
	if err != nil {
		messageBox(hwnd, "无法更新", err.Error())
		return
	}
	ui.cfg.Entries[idx] = *e
	persistEntries(hwnd)
}

func deleteEntry(hwnd win.HWND) {
	idx := int(win.SendMessage(ui.list, lbGetCurSel, 0, 0))
	if idx < 0 || idx >= len(ui.cfg.Entries) {
		messageBox(hwnd, "无法删除", "请先在左侧选择一个条目")
		return
	}
	removed := ui.cfg.Entries[idx]
	ui.cfg.Entries = append(ui.cfg.Entries[:idx], ui.cfg.Entries[idx+1:]...)
	if !persistEntries(hwnd) {
		ui.cfg.Entries = append(ui.cfg.Entries[:idx], append([]model.Entry{removed}, ui.cfg.Entries[idx:]...)...)
		return
	}
	clearForm()
}

func saveConfig(hwnd win.HWND) {
	// 「保存配置」只负责监听端口。条目由「添加 / 修改 / 删除」即时写入，
	// 这样不会再出现「表单被清空后按保存，把选中条目覆盖掉」的问题。
	port := strings.TrimSpace(getText(ui.port))
	if port == "" {
		messageBox(hwnd, "无法保存", "监听端口不能为空")
		return
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			messageBox(hwnd, "无法保存", "端口只能是数字")
			return
		}
	}
	ui.cfg.ListenAddr = "0.0.0.0:" + port
	if err := config.Save(ui.cfg); err != nil {
		messageBox(hwnd, "保存失败", err.Error())
		return
	}
	updatePhoneAddress(hwnd)
	messageBox(hwnd, "已保存", "端口设置已保存，托盘会自动重载。\n如修改了端口，需重启托盘程序。")
}

func updatePhoneAddress(hwnd win.HWND) {
	win.InvalidateRect(hwnd, nil, true)
}

func copyPhoneAddress(hwnd win.HWND) {
	text := netutil.PhoneAddress(ui.cfg.ListenAddr)
	if err := setClipboardText(hwnd, text); err != nil {
		messageBox(hwnd, "复制失败", err.Error())
		return
	}
	messageBox(hwnd, "已复制", "已复制到剪贴板：\n"+text)
}

func allowFirewall(hwnd win.HWND) {
	port := strings.TrimSpace(getText(ui.port))
	if port == "" {
		port = netutil.ListenPort(ui.cfg.ListenAddr)
	}
	args := fmt.Sprintf(
		`/c netsh advfirewall firewall delete rule name="Remote Launcher" >nul 2>&1 & netsh advfirewall firewall add rule name="Remote Launcher" dir=in action=allow protocol=TCP localport=%s`,
		port,
	)
	ok := win.ShellExecute(
		0,
		windows.StringToUTF16Ptr("runas"),
		windows.StringToUTF16Ptr("cmd.exe"),
		windows.StringToUTF16Ptr(args),
		nil,
		0,
	)
	if ok {
		messageBox(hwnd, "已放行", "防火墙规则已添加。\n如弹出管理员授权窗口请点击\"是\"。")
	} else {
		messageBox(hwnd, "未完成", "放行未执行（可能拒绝了管理员授权），\n手机可能连不上电脑，可稍后重试。")
	}
}

func setClipboardText(hwnd win.HWND, s string) error {
	if !win.OpenClipboard(hwnd) {
		return errors.New("无法打开剪贴板")
	}
	defer win.CloseClipboard()
	win.EmptyClipboard()
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return err
	}
	hMem := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(len(u16)*2))
	if hMem == 0 {
		return errors.New("内存分配失败")
	}
	p := win.GlobalLock(hMem)
	if p == nil {
		return errors.New("内存锁定失败")
	}
	win.MoveMemory(p, unsafe.Pointer(&u16[0]), uintptr(len(u16)*2))
	win.GlobalUnlock(hMem)
	if win.SetClipboardData(win.CF_UNICODETEXT, win.HANDLE(hMem)) == 0 {
		win.GlobalFree(hMem)
		return errors.New("写入剪贴板失败")
	}
	return nil
}

// ---------------------------------------------------------------------------
// GDI / 字体 / 工具函数
// ---------------------------------------------------------------------------

// fillRound 画一个带 1px 描边的抗锯齿圆角矩形。
func fillRound(hdc win.HDC, x, y, w, h, radius int32, bg, br win.COLORREF) {
	fillRoundEx(hdc, x, y, w, h, radius, bg, br, 1)
}

// fillRoundEx 先铺描边色，再内缩 border 像素铺底色，得到平滑的 1px 边框。
func fillRoundEx(hdc win.HDC, x, y, w, h, radius int32, bg, br win.COLORREF, border int32) {
	if w <= 0 || h <= 0 {
		return
	}
	g := gdipGraphics(hdc)
	if g == 0 {
		// GDI+ 不可用时退回 GDI，至少不会画不出来
		fill := createSolidBrush(bg)
		pen := createPen(br)
		ob := win.SelectObject(hdc, win.HGDIOBJ(fill))
		op := win.SelectObject(hdc, pen)
		win.RoundRect(hdc, x, y, x+w, y+h, radius*2, radius*2)
		win.SelectObject(hdc, ob)
		win.SelectObject(hdc, op)
		win.DeleteObject(win.HGDIOBJ(fill))
		win.DeleteObject(pen)
		return
	}
	defer procGdipDeleteGraphics.Call(g)

	if br != bg && border > 0 {
		gpFillPolygon(g, roundRectPoints(x, y, x+w, y+h, radius), br)
		gpFillPolygon(g, roundRectPoints(x+border, y+border, x+w-border, y+h-border, radius-border), bg)
		return
	}
	gpFillPolygon(g, roundRectPoints(x, y, x+w, y+h, radius), bg)
}

// strokeRound 只画一圈描边（用于输入框/列表框的外框）。
func strokeRound(hdc win.HDC, x, y, w, h, radius, border int32, color win.COLORREF) {
	if w <= 0 || h <= 0 {
		return
	}
	g := gdipGraphics(hdc)
	if g == 0 {
		return
	}
	defer procGdipDeleteGraphics.Call(g)
	outer := roundRectPoints(x, y, x+w, y+h, radius)
	inner := roundRectPoints(x+border, y+border, x+w-border, y+h-border, radius-border)
	gpFillRing(g, outer, inner, color)
}

// gdipGraphics 从 HDC 建一个开启抗锯齿的 Graphics，用完要 Delete。
func gdipGraphics(hdc win.HDC) uintptr {
	if !gdiplusStartup() {
		return 0
	}
	var g uintptr
	if st, _, _ := procGdipCreateFromHDC.Call(uintptr(hdc), uintptr(unsafe.Pointer(&g))); st != 0 || g == 0 {
		return 0
	}
	procGdipSetSmoothingMode.Call(g, 4) // SmoothingModeAntiAlias
	return g
}

// roundRectPoints 用多边形逼近圆角矩形（每角 8 段，误差 < 0.1px）。
func roundRectPoints(x0, y0, x1, y1, radius int32) []win.POINT {
	w, h := x1-x0, y1-y0
	if radius < 1 {
		radius = 1
	}
	if maxR := min32(w, h) / 2; radius > maxR {
		radius = maxR
	}
	if radius < 1 {
		return []win.POINT{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	}
	const seg = 8
	r := float64(radius)
	corners := [4]struct {
		cx, cy float64
		start  float64
	}{
		{float64(x1-radius), float64(y0+radius), -90}, // 右上
		{float64(x1-radius), float64(y1-radius), 0},   // 右下
		{float64(x0+radius), float64(y1-radius), 90},  // 左下
		{float64(x0+radius), float64(y0+radius), 180}, // 左上
	}
	pts := make([]win.POINT, 0, 4*(seg+1))
	for _, c := range corners {
		for i := 0; i <= seg; i++ {
			a := (c.start + 90*float64(i)/seg) * math.Pi / 180
			pts = append(pts, win.POINT{
				X: int32(math.Round(c.cx + r*math.Cos(a))),
				Y: int32(math.Round(c.cy + r*math.Sin(a))),
			})
		}
	}
	return pts
}

func gpFillPolygon(g uintptr, pts []win.POINT, color win.COLORREF) {
	if len(pts) < 3 {
		return
	}
	var path uintptr
	if st, _, _ := procGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path))); st != 0 || path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)
	procGdipAddPathPolygonI.Call(path, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	gpFillPathWith(g, path, color)
}

// gpFillRing 用奇偶填充规则填两个多边形的差集，得到一圈描边。
func gpFillRing(g uintptr, outer, inner []win.POINT, color win.COLORREF) {
	if len(outer) < 3 || len(inner) < 3 {
		return
	}
	var path uintptr
	if st, _, _ := procGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path))); st != 0 || path == 0 {
		return
	}
	defer procGdipDeletePath.Call(path)
	procGdipAddPathPolygonI.Call(path, uintptr(unsafe.Pointer(&outer[0])), uintptr(len(outer)))
	procGdipAddPathPolygonI.Call(path, uintptr(unsafe.Pointer(&inner[0])), uintptr(len(inner)))
	gpFillPathWith(g, path, color)
}

func gpFillPathWith(g, path uintptr, color win.COLORREF) {
	// COLORREF 是 0x00BBGGRR，GDI+ 要 0xAARRGGBB，必须把 R/B 换回来
	r := uint32(byte(color))
	gg := uint32(byte(color >> 8))
	b := uint32(byte(color >> 16))
	argb := uint32(0xFF000000) | (r << 16) | (gg << 8) | b
	var brush uintptr
	if st, _, _ := procGdipCreateSolidFill.Call(uintptr(argb), uintptr(unsafe.Pointer(&brush))); st != 0 || brush == 0 {
		return
	}
	defer procGdipDeleteBrush.Call(brush)
	procGdipFillPath.Call(g, brush, path)
}

// fillRect 用纯色铺满一块矩形（用于擦掉 owner-draw 控件背后的方形底色）。
func fillRect(hdc win.HDC, rc win.RECT, color win.COLORREF) {
	brush := createSolidBrush(color)
	old := win.SelectObject(hdc, win.HGDIOBJ(brush))
	procPatBlt.Call(uintptr(hdc), uintptr(rc.Left), uintptr(rc.Top),
		uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top), patCopy)
	win.SelectObject(hdc, old)
	win.DeleteObject(win.HGDIOBJ(brush))
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func drawDot(hdc win.HDC, cx, cy, r int32, color win.COLORREF) {
	fillRound(hdc, cx-r, cy-r, r*2, r*2, r, color, color)
}

func drawText(hdc win.HDC, s string, x, y, w, h int32, color win.COLORREF, font win.HFONT, flags uint32) {
	rc := win.RECT{Left: x, Top: y, Right: x + w, Bottom: y + h}
	win.SetBkMode(hdc, win.TRANSPARENT)
	win.SetTextColor(hdc, color)
	var old win.HGDIOBJ
	if font != 0 {
		old = win.SelectObject(hdc, win.HGDIOBJ(font))
	}
	win.DrawTextEx(hdc, windows.StringToUTF16Ptr(s), -1, &rc, flags, nil)
	if font != 0 && old != 0 {
		win.SelectObject(hdc, old)
	}
}

func blend(a, b win.COLORREF, t float64) win.COLORREF {
	ar, ag, ab := float64(byte(a)), float64(byte(a>>8)), float64(byte(a>>16))
	br, bg, bb := float64(byte(b)), float64(byte(b>>8)), float64(byte(b>>16))
	r := byte(ar*t + br*(1-t))
	g := byte(ag*t + bg*(1-t))
	bl := byte(ab*t + bb*(1-t))
	return win.COLORREF(uint32(r) | uint32(g)<<8 | uint32(bl)<<16)
}

func darken(c win.COLORREF) win.COLORREF {
	r := (byte(c) * 80) / 100
	g := (byte(c>>8) * 80) / 100
	b := (byte(c>>16) * 80) / 100
	return win.COLORREF(uint32(b)<<16 | uint32(g)<<8 | uint32(r))
}

func createSolidBrush(color win.COLORREF) win.HBRUSH {
	h, _, _ := procCreateSolidBrush.Call(uintptr(color))
	return win.HBRUSH(h)
}

func createPen(color win.COLORREF) win.HGDIOBJ {
	h, _, _ := procCreatePen.Call(psSolid, 1, uintptr(color))
	return win.HGDIOBJ(h)
}

func ctlID(h win.HWND) int {
	id, _, _ := procGetDlgCtrlID.Call(uintptr(h))
	return int(int32(id))
}

func makeFont(height, weight int32) win.HFONT {
	lf := &win.LOGFONT{
		LfHeight:  height,
		LfWeight:  weight,
		LfCharSet: win.DEFAULT_CHARSET,
		LfQuality: win.CLEARTYPE_QUALITY,
	}
	copy(lf.LfFaceName[:], windows.StringToUTF16(fontFaceName))
	return win.CreateFontIndirect(lf)
}

// initUIResources 把字体、画刷、窗口图标、窗口过程与窗口类限制为整个进程只创建一次。
// 之前每次打开设置窗口都重复注册窗口类 / 内存字体 / GDI 对象：
// RegisterClassEx 同名类第二次必定失败，会导致「第一次能打开、关闭后再点没反应」；
// 字体与 GDI 对象重复创建则会让内存持续累积。
var uiResourcesOnce sync.Once
var windowClassOK bool

func initUIResources() bool {
	uiResourcesOnce.Do(func() {
		gdiplusStartup()
		initFonts()
		loadHeaderIcon()
		hbrBG = createSolidBrush(colBG)
		hbrCard = createSolidBrush(colCard)
		hbrCardAlt = createSolidBrush(colCardAlt)

		wndProcCallback = syscall.NewCallback(wndProc)
		hInst := win.GetModuleHandle(nil)
		wc := win.WNDCLASSEX{
			CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
			Style:         0x0002 | 0x0001,
			LpfnWndProc:   wndProcCallback,
			HInstance:     hInst,
			HbrBackground: hbrBG,
			HIcon:         headerIcon,
			HIconSm:       headerIcon,
			LpszClassName: &windowClass[0],
		}
		windowClassOK = win.RegisterClassEx(&wc) != 0
	})
	return windowClassOK
}

func initFonts() {
	// 尝试把内置的 MiSans 注册为内存字体，失败则安全回退到系统雅黑
	var n1, n2 uint32
	h1 := win.AddFontMemResourceEx(uintptr(unsafe.Pointer(&fontRegular[0])),
		uint32(len(fontRegular)), nil, &n1)
	h2 := win.AddFontMemResourceEx(uintptr(unsafe.Pointer(&fontBold[0])),
		uint32(len(fontBold)), nil, &n2)
	if h1 != 0 && n1 > 0 && h2 != 0 && n2 > 0 {
		fontFaceName = "MiSans"
		fontHandles = []win.HANDLE{h1, h2}
	}

	fontTitle = makeFont(-25, 700)
	fontBig = makeFont(-21, 700)
	fontSection = makeFont(-16, 700)
	fontLabel = makeFont(-13, 700)
	uiFont = makeFont(-14, 400)
	fontHeavy = makeFont(-14, 700)
	fontCaption = makeFont(-12, 400)
	fontSmall = makeFont(-11, 700)
}

// applyDarkTitleBar 让系统标题栏跟随深色主题（Windows 10 / 11）。
func applyDarkTitleBar(hwnd win.HWND) {
	dark := uint32(1)
	procDwmSetWindowAttr.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	caption := uint32(colBG)
	procDwmSetWindowAttr.Call(uintptr(hwnd), 35, uintptr(unsafe.Pointer(&caption)), 4) // DWMWA_CAPTION_COLOR
	txt := uint32(colText)
	procDwmSetWindowAttr.Call(uintptr(hwnd), 36, uintptr(unsafe.Pointer(&txt)), 4) // DWMWA_TEXT_COLOR
}

func loadHeaderIcon() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	h := win.ExtractIcon(0, windows.StringToUTF16Ptr(exe), 0)
	if uintptr(h) > 1 {
		headerIcon = h
	}
}

func setText(h win.HWND, text string) {
	win.SendMessage(h, wmSetText, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))))
}

func getText(h win.HWND) string {
	n := int(win.SendMessage(h, wmGetTextLen, 0, 0))
	if n <= 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	win.SendMessage(h, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return windows.UTF16ToString(buf)
}

func indexIn(items []string, v string) int {
	for i, item := range items {
		if item == v {
			return i
		}
	}
	return 0
}

func messageBox(hwnd win.HWND, title, text string) {
	win.MessageBox(hwnd, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(title), 0x00000040)
}
