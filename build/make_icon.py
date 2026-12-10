"""生成远程启动的 Windows 图标：白色圆角方形底 + 蓝色火箭。

源图 assets/app_icon.png 是 2048 的透明底火箭，这里把它合成到白色圆角底上，
并按每个尺寸单独重绘（而不是把 256 图缩放），因此 16/24/32 这些小编也不会糊。

输出：assets/tray.ico（exe 文件图标：白底圆角 + 蓝火箭）
      internal/tray/tray.ico（托盘图标：透明底 + 白火箭）
每档单独重绘；<=64 用 BMP 帧，128/256 用 PNG 帧。
"""
import os
import struct
import sys
from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(ROOT, "assets", "app_icon.png")
OUT = os.path.join(ROOT, "assets", "tray.ico")
TRAY = os.path.join(ROOT, "internal", "tray", "tray.ico")

SIZES = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256]
# 托盘图标：透明底 + 纯白火箭，只做通知区域用得到的几档
SIZES_TRAY = [16, 20, 24, 32, 40, 48, 64]

WHITE = (255, 255, 255, 255)
SHADE = (246, 249, 253, 255)  # 底部极淡的冷色，避免纯白死板
SS = 8  # 圆角底图的超采样倍数


def load_rocket():
    im = Image.open(SRC).convert("RGBA")
    bbox = im.getchannel("A").getbbox()
    return im.crop(bbox)


def rounded_bg(size, radius_ratio=0.225):
    """超采样画圆角方形，得到平滑边缘。"""
    big = size * SS
    img = Image.new("RGBA", (big, big), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    r = int(big * radius_ratio)
    # 竖向极淡渐变：上白下微冷灰
    for y in range(big):
        t = y / (big - 1)
        c = tuple(int(WHITE[i] * (1 - t) + SHADE[i] * t) for i in range(3)) + (255,)
        d.line([(0, y), (big, y)], fill=c)
    mask = Image.new("L", (big, big), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, big - 1, big - 1], radius=r, fill=255)
    img.putalpha(mask)
    return img.resize((size, size), Image.LANCZOS)


def compose(size):
    rocket = ROCKET
    # 小尺寸把火箭放大一点，避免细节糊成一团
    if size <= 20:
        fill = 0.82
    elif size <= 32:
        fill = 0.76
    elif size <= 48:
        fill = 0.71
    else:
        fill = 0.66

    canvas = rounded_bg(size)
    target = max(1, int(size * fill))
    rw, rh = rocket.size
    scale = target / max(rw, rh)
    rimg = rocket.resize((max(1, round(rw * scale)), max(1, round(rh * scale))), Image.LANCZOS)
    # 视觉居中：稍微上移一点点，火箭的火焰尾巴本来就长
    px = (size - rimg.width) // 2
    py = (size - rimg.height) // 2 - max(0, round(size * 0.012))
    canvas.alpha_composite(rimg, (px, py))
    return canvas


def compose_tray(size):
    """托盘图标：不画底，直接把火箭染成纯白，靠原图的透明镂空保留舷窗和尾翼细节。"""
    if size <= 24:
        fill = 0.96
    elif size <= 32:
        fill = 0.92
    else:
        fill = 0.88

    target = max(1, int(size * fill))
    rw, rh = ROCKET.size
    scale = target / max(rw, rh)
    rimg = ROCKET.resize((max(1, round(rw * scale)), max(1, round(rh * scale))), Image.LANCZOS)

    # 只换颜色：alpha（也就是镂空形状）原样保留
    white = Image.new("RGBA", rimg.size, (255, 255, 255, 255))
    white.putalpha(rimg.getchannel("A"))

    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    px = (size - white.width) // 2
    py = (size - white.height) // 2
    canvas.alpha_composite(white, (px, py))
    return canvas


def bmp_frame(img):
    """ICO 里的 32bpp BMP 帧：BITMAPINFOHEADER + BGRA(自下而上) + AND 掩码。"""
    w, h = img.size
    header = struct.pack(
        "<IiiHHIIiiII", 40, w, h * 2, 1, 32, 0, w * h * 4, 0, 0, 0, 0
    )
    px = img.load()
    body = bytearray()
    for y in range(h - 1, -1, -1):
        for x in range(w):
            r, g, b, a = px[x, y]
            body += bytes((b, g, r, a))
    mask_row = ((w + 31) // 32) * 4
    mask = bytes(mask_row * h)  # 有 alpha 时掩码全 0 即可
    return header + bytes(body) + mask


def png_frame(img):
    import io
    buf = io.BytesIO()
    img.save(buf, "PNG", optimize=True)
    return buf.getvalue()


def write_ico(path, images):
    frames = []
    for size, img in images:
        data = png_frame(img) if size >= 128 else bmp_frame(img)
        frames.append((size, data))
    count = len(frames)
    out = struct.pack("<HHH", 0, 1, count)
    offset = 6 + 16 * count
    dir_entries = b""
    blob = b""
    for size, data in frames:
        w = 0 if size >= 256 else size
        dir_entries += struct.pack("<BBBBHHII", w, w, 0, 0, 1, 32, len(data), offset)
        offset += len(data)
        blob += data
    with open(path, "wb") as f:
        f.write(out + dir_entries + blob)


def main():
    global ROCKET
    ROCKET = load_rocket()
    images = [(s, compose(s)) for s in SIZES]
    write_ico(OUT, images)
    write_ico(TRAY, [(s, compose_tray(s)) for s in SIZES_TRAY])
    print("icon written:", OUT, os.path.getsize(OUT), "bytes;", len(images), "sizes")
    # 导出预览便于肉眼检查（分享包里可能还没有 dist 目录）
    dist_dir = os.path.join(ROOT, "dist")
    os.makedirs(dist_dir, exist_ok=True)
    preview = os.path.join(dist_dir, "_icon_preview.png")
    sheet = Image.new("RGBA", (4 + sum(1 for s in [16, 24, 32, 48, 64, 128, 256] for _ in [0]) * 140, 150),
                      (14, 19, 27, 255))
    x = 10
    for s in [16, 24, 32, 48, 64, 128, 256]:
        img = dict(images)[s]
        sheet.alpha_composite(img, (x, 10))
        # 放大一份看锯齿
        zoom = img.resize((s * 2, s * 2), Image.NEAREST)
        sheet.alpha_composite(zoom, (x, 10 + 128))
        x += max(s * 2, 40) + 12
    sheet.save(preview)
    print("preview:", preview)


if __name__ == "__main__":
    sys.exit(main())
