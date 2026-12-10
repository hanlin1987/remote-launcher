package iconutil

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// maxSide 把手机端图标压到 128×128，避免每次 /state 轮询传输大图。
const maxSide = 128

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

// ToDataURL 读取用户指定的 logo，转换成可直接放进 /state icon 字段的 data URL。
// 支持 PNG / JPG / GIF / ICO；BMP / WebP 原样透传（手机端 Skia 可解码）。
func ToDataURL(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(path))
	var img image.Image

	switch ext {
	case ".png":
		img, err = png.Decode(bytes.NewReader(b))
	case ".jpg", ".jpeg":
		img, err = jpeg.Decode(bytes.NewReader(b))
	case ".gif":
		img, err = gif.Decode(bytes.NewReader(b))
	case ".ico":
		img, err = decodeICO(b)
	case ".bmp", ".webp":
		mime := "image/bmp"
		if ext == ".webp" {
			mime = "image/webp"
		}
		return fmt.Sprintf("data:%s;base64,%s", mime,
			base64.StdEncoding.EncodeToString(b)), nil
	default:
		return "", fmt.Errorf("暂不支持 %s，请选择 PNG / JPG / ICO 图片", ext)
	}
	if err != nil {
		return "", fmt.Errorf("图片读取失败：%w", err)
	}
	out, err := resizeToPNG(img, maxSide)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out), nil
}

// resizeToPNG 等比缩放并居中放到方形透明画布上，保持手机端图标整齐。
func resizeToPNG(src image.Image, max int) ([]byte, error) {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("图片尺寸无效")
	}
	scale := math.Min(float64(max)/float64(sw), float64(max)/float64(sh))
	if scale > 1 {
		scale = 1
	}
	dw := int(math.Max(1, math.Round(float64(sw)*scale)))
	dh := int(math.Max(1, math.Round(float64(sh)*scale)))

	dst := image.NewNRGBA(image.Rect(0, 0, max, max))
	ox, oy := (max-dw)/2, (max-dh)/2
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + int(float64(y)/float64(dh)*float64(sh))
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		for x := 0; x < dw; x++ {
			sx := b.Min.X + int(float64(x)/float64(dw)*float64(sw))
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			c, ok := color.NRGBAModel.Convert(src.At(sx, sy)).(color.NRGBA)
			if !ok {
				c = color.NRGBA{A: 255}
			}
			dst.SetNRGBA(ox+x, oy+y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decodeICO 从 ICO 容器里挑最大的一帧；现代 ICO 多内嵌 PNG，老 ICO 为 DIB。
func decodeICO(b []byte) (image.Image, error) {
	if len(b) < 6 ||
		binary.LittleEndian.Uint16(b[0:2]) != 0 ||
		binary.LittleEndian.Uint16(b[2:4]) != 1 {
		return nil, errors.New("不是有效的 ICO 文件")
	}
	count := int(binary.LittleEndian.Uint16(b[4:6]))
	if count <= 0 {
		return nil, errors.New("ICO 中没有图像")
	}

	type frame struct {
		w, h, off, size int
		isPNG           bool
	}
	best := frame{}
	bestScore := -1
	for i := 0; i < count && 6+i*16+16 <= len(b); i++ {
		p := 6 + i*16
		w := int(b[p])
		if w == 0 {
			w = 256
		}
		h := int(b[p+1])
		if h == 0 {
			h = 256
		}
		size := int(binary.LittleEndian.Uint32(b[p+8 : p+12]))
		off := int(binary.LittleEndian.Uint32(b[p+12 : p+16]))
		if off < 0 || size <= 0 || off+size > len(b) {
			continue
		}
		isPNG := bytes.HasPrefix(b[off:off+size], pngSignature)
		score := w*h*10 + 1
		if isPNG {
			score += 5
		}
		if score > bestScore {
			bestScore = score
			best = frame{w: w, h: h, off: off, size: size, isPNG: isPNG}
		}
	}
	if bestScore < 0 {
		return nil, errors.New("ICO 中没有可用图像")
	}
	data := b[best.off : best.off+best.size]
	if best.isPNG {
		return png.Decode(bytes.NewReader(data))
	}
	return decodeDIB(data, best.w, best.h)
}

// decodeDIB 解析 ICO 里的 BITMAPINFOHEADER（32/24/8 位，BI_RGB）。
func decodeDIB(d []byte, w, h int) (image.Image, error) {
	if len(d) < 40 {
		return nil, errors.New("ICO 图像数据太短")
	}
	headerSize := int(binary.LittleEndian.Uint32(d[0:4]))
	if headerSize < 40 {
		headerSize = 40
	}
	width := int(int32(binary.LittleEndian.Uint32(d[4:8])))
	height2 := int(int32(binary.LittleEndian.Uint32(d[8:12])))
	bpp := int(binary.LittleEndian.Uint16(d[14:16]))
	compression := binary.LittleEndian.Uint32(d[16:20])
	if width <= 0 || (bpp != 32 && bpp != 24 && bpp != 8) {
		return nil, errors.New("暂不支持该 ICO 编码，请换用 PNG 图片")
	}
	if compression != 0 {
		return nil, errors.New("暂不支持压缩的 ICO，请换用 PNG 图片")
	}

	rows := height2 / 2 // ICO DIB 高度 = 图像高 × 2（XOR + AND）
	if rows <= 0 {
		rows = h
	}
	palCount := 0
	var palette []color.NRGBA
	if bpp == 8 {
		palCount = int(binary.LittleEndian.Uint32(d[32:36]))
		if palCount <= 0 {
			palCount = 256
		}
		for i := 0; i < palCount && 40+i*4+4 <= len(d); i++ {
			p := 40 + i*4
			palette = append(palette, color.NRGBA{
				B: d[p], G: d[p+1], R: d[p+2], A: 255,
			})
		}
	}
	rowBytes := ((width*bpp + 31) / 32) * 4
	xorOff := headerSize + palCount*4
	if len(d) < xorOff+rowBytes*rows {
		return nil, errors.New("ICO 像素数据不完整")
	}
	andStride := ((width + 31) / 32) * 4
	andOff := xorOff + rowBytes*rows

	img := image.NewNRGBA(image.Rect(0, 0, width, rows))
	for y := 0; y < rows; y++ {
		srcY := rows - 1 - y // DIB 自下而上
		row := d[xorOff+srcY*rowBytes:]
		mask := byte(0)
		for x := 0; x < width; x++ {
			var c color.NRGBA
			switch bpp {
			case 32:
				p := x * 4
				c = color.NRGBA{B: row[p], G: row[p+1], R: row[p+2], A: row[p+3]}
			case 24:
				p := x * 3
				c = color.NRGBA{B: row[p], G: row[p+1], R: row[p+2], A: 255}
			case 8:
				idx := int(row[x])
				if idx < len(palette) {
					c = palette[idx]
				} else {
					c = color.NRGBA{A: 255}
				}
			}
			// 32 位用 XOR 里的 alpha；24/8 位靠 AND 掩码表示透明。
			if bpp != 32 && andOff+srcY*andStride+x/8 < len(d) {
				mask = d[andOff+srcY*andStride+x/8]
				if mask&(0x80>>uint(x%8)) != 0 {
					c.A = 0
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img, nil
}
