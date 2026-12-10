//go:build windows

package iconutil

import (
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32 = windows.NewLazySystemDLL("shell32.dll")
	modUser32  = windows.NewLazySystemDLL("user32.dll")
	modGdi32   = windows.NewLazySystemDLL("gdi32.dll")

	procSHDefExtractIcon = modShell32.NewProc("SHDefExtractIconW")
	procExtractIconW     = modShell32.NewProc("ExtractIconW")
	procGetIconInfo      = modUser32.NewProc("GetIconInfo")
	procDestroyIcon      = modUser32.NewProc("DestroyIcon")
	procGetDC            = modUser32.NewProc("GetDC")
	procReleaseDC        = modUser32.NewProc("ReleaseDC")
	procGetObjectW       = modGdi32.NewProc("GetObjectW")
	procGetDIBits        = modGdi32.NewProc("GetDIBits")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  windows.Handle
	hbmColor windows.Handle
}

type winBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       unsafe.Pointer
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

// FromExecutable 提取 exe / dll 自身图标，转成手机端可直接显示的 data URL。
// 优先取 256×256 图标；程序没有图标时退回系统默认的大图标。
func FromExecutable(path string) (string, error) {
	img, err := executableIconImage(path)
	if err != nil {
		return "", err
	}
	out, err := resizeToPNG(img, maxSide)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out), nil
}

func executableIconImage(path string) (image.Image, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	var large, small windows.Handle
	procSHDefExtractIcon.Call(
		uintptr(unsafe.Pointer(p)),
		0, 0,
		uintptr(unsafe.Pointer(&large)),
		uintptr(unsafe.Pointer(&small)),
		256,
	)
	if large == 0 {
		h, _, _ := procExtractIconW.Call(0, uintptr(unsafe.Pointer(p)), 0)
		large = windows.Handle(h)
	}
	if large == 0 {
		return nil, errors.New("该程序没有可用的图标")
	}
	defer procDestroyIcon.Call(uintptr(large))
	if small != 0 {
		defer procDestroyIcon.Call(uintptr(small))
	}

	var ii iconInfo
	ok, _, _ := procGetIconInfo.Call(uintptr(large), uintptr(unsafe.Pointer(&ii)))
	if ok == 0 {
		return nil, errors.New("读取图标信息失败")
	}
	if ii.hbmColor != 0 {
		defer procDeleteObject.Call(uintptr(ii.hbmColor))
	}
	if ii.hbmMask != 0 {
		defer procDeleteObject.Call(uintptr(ii.hbmMask))
	}
	if ii.hbmColor == 0 {
		return nil, errors.New("该程序只有单色图标，无法提取")
	}

	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)

	var bm winBitmap
	n, _, _ := procGetObjectW.Call(uintptr(ii.hbmColor), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	if n == 0 || bm.bmWidth <= 0 || bm.bmHeight <= 0 {
		return nil, errors.New("图标位图信息无效")
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)

	bi := bitmapInfoHeader{
		size:    uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		width:   int32(w),
		height:  int32(h),
		planes:  1,
		bitCount: 32,
	}
	buf := make([]byte, w*h*4)
	got, _, _ := procGetDIBits.Call(
		hdc,
		uintptr(ii.hbmColor),
		0,
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
	)
	if got == 0 {
		return nil, fmt.Errorf("读取图标像素失败（%dx%d）", w, h)
	}

	// 32 位 DIB 自下而上存储，翻转成正常的图像坐标。
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		src := (h - 1 - y) * w * 4
		for x := 0; x < w; x++ {
			i := src + x*4
			img.SetNRGBA(x, y, color.NRGBA{
				R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3],
			})
		}
	}
	return img, nil
}
