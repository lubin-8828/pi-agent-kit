#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Flash Notify 图标生成器
生成多个候选方案的 .ico 文件和对比预览图
"""
import math
import os
import numpy as np
from PIL import Image, ImageDraw, ImageFont

OUT_DIR = os.path.dirname(os.path.abspath(__file__))

# 主题色
GREEN = (85, 189, 88)      # #55bd58 产品主色
BLUE = (66, 153, 225)      # 安装包用蓝色
PURPLE = (139, 92, 246)    # #8B5CF6 紫色边框
DARK_GOLD = (184, 134, 11) # #B8860B 暗金色闪电
DARK_BG = (18, 22, 28)     # 深色背景（近黑）


def render_base(size, border_ratio=0.16, fg=GREEN, bg=DARK_BG,
                radius_ratio=0.22, ss=4):
    """
    渲染基础图标：圆角矩形深色背景 + 四周渐变边框（与程序效果一致）
    返回 RGBA numpy 数组 (S, S, 4) 和辅助信息
    """
    S = size * ss
    yy, xx = np.mgrid[0:S, 0:S].astype(np.float64) + 0.5
    half = S / 2.0
    radius = S * radius_ratio
    border_w = S * border_ratio

    # 圆角矩形 SDF
    dx = np.abs(xx - half) - (half - radius)
    dy = np.abs(yy - half) - (half - radius)
    ax = np.maximum(dx, 0.0)
    ay = np.maximum(dy, 0.0)
    outside = np.hypot(ax, ay)
    inside = np.minimum(np.maximum(dx, dy), 0.0)
    sdf = outside + inside - radius      # <0 外部, >0 内部
    depth = -sdf                          # 进入矩形的深度

    coverage = np.clip(depth + 0.5, 0.0, 1.0)

    r = np.zeros((S, S), np.float64)
    g = np.zeros((S, S), np.float64)
    b = np.zeros((S, S), np.float64)
    a = np.zeros((S, S), np.float64)

    # 边框渐变区（前50%实色 + 后50%线性渐隐，与 flash_notify 效果一致）
    in_border = (depth > -0.5) & (depth < border_w)
    t = np.clip(depth / border_w, 0.0, 1.0)  # 0=外缘 1=内缘
    alpha_factor = np.clip(2.0 * (1.0 - t), 0.0, 1.0)
    r[in_border] = fg[0]
    g[in_border] = fg[1]
    b[in_border] = fg[2]
    a[in_border] = alpha_factor[in_border] * 255.0

    # 背景区
    in_bg = depth >= border_w
    r[in_bg] = bg[0]
    g[in_bg] = bg[1]
    b[in_bg] = bg[2]
    a[in_bg] = 255.0

    # 统一应用边缘抗锯齿覆盖率
    a = a * coverage

    return r, g, b, a, S, xx, yy, half


def overlay_dot(r, g, b, a, xx, yy, half, S, color, dot_ratio=0.09):
    """中心叠加通知圆点（带柔和光晕）"""
    dot_r = S * dot_ratio
    dist = np.hypot(xx - half, yy - half)

    # 光晕（径向渐隐）
    glow_r = dot_r * 2.2
    glow = np.clip(1.0 - dist / glow_r, 0.0, 1.0) ** 2 * 0.35
    in_glow = glow > 0
    r[in_glow] = color[0] * glow[in_glow] + r[in_glow] * (1 - glow[in_glow])
    g[in_glow] = color[1] * glow[in_glow] + g[in_glow] * (1 - glow[in_glow])
    b[in_glow] = color[2] * glow[in_glow] + b[in_glow] * (1 - glow[in_glow])
    a[in_glow] = np.maximum(a[in_glow], glow[in_glow] * 255)

    # 实心圆点
    cov = np.clip(dot_r + 0.5 - dist, 0.0, 1.0)
    in_dot = cov > 0
    cv = cov[in_dot]
    r[in_dot] = color[0] * cv + r[in_dot] * (1 - cv)
    g[in_dot] = color[1] * cv + g[in_dot] * (1 - cv)
    b[in_dot] = color[2] * cv + b[in_dot] * (1 - cv)
    a[in_dot] = np.maximum(a[in_dot], cv * 255)
    return r, g, b, a


def overlay_bolt(r, g, b, a, S, color):
    """中心叠加闪电符号（flash 的含义）"""
    # 闪电多边形顶点（归一化坐标）
    pts = np.array([
        (0.56, 0.14),
        (0.33, 0.54),
        (0.46, 0.54),
        (0.42, 0.86),
        (0.68, 0.44),
        (0.54, 0.44),
    ]) * S

    img = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    dr = ImageDraw.Draw(img)
    dr.polygon([tuple(p) for p in pts], fill=(*color, 255))

    bolt = np.asarray(img).astype(np.float64)
    ba = bolt[..., 3:4] / 255.0
    r = bolt[..., 0:1] * ba + r[..., None] * (1 - ba)
    g = bolt[..., 1:2] * ba + g[..., None] * (1 - ba)
    b = bolt[..., 2:3] * ba + b[..., None] * (1 - ba)
    a = np.maximum(a[..., None], bolt[..., 3:4])
    return r[..., 0], g[..., 0], b[..., 0], a[..., 0]


def overlay_download(r, g, b, a, S, color):
    """中心叠加下载箭头（安装包含义）"""
    img = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    dr = ImageDraw.Draw(img)
    w = S * 0.13           # 竖杆半宽
    x0, x1 = S * 0.5 - w, S * 0.5 + w
    dr.rectangle([x0, S * 0.22, x1, S * 0.52], fill=(*color, 255))
    dr.polygon([(S * 0.22, S * 0.52), (S * 0.78, S * 0.52), (S * 0.5, S * 0.80)],
               fill=(*color, 255))
    # 底部托盘线
    dr.rectangle([S * 0.24, S * 0.84, S * 0.76, S * 0.90], fill=(*color, 255))

    ov = np.asarray(img).astype(np.float64)
    oa = ov[..., 3:4] / 255.0
    r = ov[..., 0:1] * oa + r[..., None] * (1 - oa)
    g = ov[..., 1:2] * oa + g[..., None] * (1 - oa)
    b = ov[..., 2:3] * oa + b[..., None] * (1 - oa)
    a = np.maximum(a[..., None], ov[..., 3:4])
    return r[..., 0], g[..., 0], b[..., 0], a[..., 0]


def to_image(r, g, b, a, size):
    rgba = np.stack([r, g, b, a], axis=-1).clip(0, 255).astype(np.uint8)
    img = Image.fromarray(rgba, 'RGBA')
    return img.resize((size, size), Image.LANCZOS)


def border_ratio_for(size):
    """小尺寸图标用更粗的边框保证可辨识度"""
    if size <= 24:
        return 0.30
    if size <= 48:
        return 0.24
    return 0.17


def save_ico(images, path):
    """手动构造 ICO 文件（所有尺寸以 PNG 格式存储，Vista+ 原生支持）
    绕过 Pillow ICO 插件丢尺寸的问题"""
    import io
    import struct

    png_datas = []
    for img in images:
        buf = io.BytesIO()
        img.save(buf, format='PNG', optimize=True)
        png_datas.append(buf.getvalue())

    header = struct.pack('<HHH', 0, 1, len(images))

    offset = 6 + 16 * len(images)
    entries = b''
    data = b''
    for img, png in zip(images, png_datas):
        w = img.width if img.width < 256 else 0   # 0 表示 256
        h = img.height if img.height < 256 else 0
        entries += struct.pack('<BBBBHHII', w, h, 0, 0, 1, 32, len(png), offset)
        data += png
        offset += len(png)

    with open(path, 'wb') as f:
        f.write(header + entries + data)


def build_icon(name, style, color=GREEN, bolt_color=None,
               sizes=(16, 32, 48, 64, 128, 256)):
    """生成完整 ICO（多尺寸）和 256 预览 PNG
    bolt_color: 中心图案（闪电/箭头/圆点）颜色，默认同边框色"""
    if bolt_color is None:
        bolt_color = color
    images = []
    for s in sizes:
        br = border_ratio_for(s)
        r, g, b, a, S, xx, yy, half = render_base(s, border_ratio=br, fg=color)

        if style == 'dot' and s >= 24:
            r, g, b, a = overlay_dot(r, g, b, a, xx, yy, half, S, bolt_color,
                                     dot_ratio=0.085 if s >= 64 else 0.11)
        elif style == 'bolt' and s >= 32:
            r, g, b, a = overlay_bolt(r, g, b, a, S, bolt_color)
        elif style == 'download' and s >= 32:
            r, g, b, a = overlay_download(r, g, b, a, S, bolt_color)

        images.append(to_image(r, g, b, a, s))

    ico_path = os.path.join(OUT_DIR, f'{name}.ico')
    save_ico(images, ico_path)
    print(f'  [OK] {name}.ico  ({", ".join(str(s) for s in sizes)}px)')
    return images


def make_preview(all_variants):
    """生成对比预览图：每个方案一行，展示 128/48/32/16 尺寸"""
    cell = 150
    label_w = 210
    rows = len(all_variants)
    show_sizes = [128, 48, 32, 16]
    W = label_w + cell * len(show_sizes)
    H = cell * rows + 50

    canvas = Image.new('RGB', (W, H), (245, 245, 245))
    dr = ImageDraw.Draw(canvas)

    # 棋盘格底纹（显示透明区域）
    def checker(img):
        bg = Image.new('RGB', img.size, (255, 255, 255))
        drw = ImageDraw.Draw(bg)
        step = max(4, img.size[0] // 16)
        for yy in range(0, img.size[1], step):
            for xx in range(0, img.size[0], step):
                if (xx // step + yy // step) % 2:
                    drw.rectangle([xx, yy, xx + step, yy + step], fill=(225, 225, 225))
        bg.paste(img, (0, 0), img)
        return bg

    try:
        font = ImageFont.truetype('segoeui.ttf', 20)
        font_b = ImageFont.truetype('segoeuib.ttf', 24)
    except OSError:
        font = font_b = ImageFont.load_default()

    dr.text((label_w, 12), '128px      48px       32px       16px',
            fill=(80, 80, 80), font=font)

    for row, (title, images) in enumerate(all_variants):
        y0 = 50 + row * cell
        dr.text((16, y0 + cell // 2 - 12), title, fill=(30, 30, 30), font=font_b)
        for col, s in enumerate(show_sizes):
            img = images[s]
            x0 = label_w + col * cell + (cell - s) // 2
            canvas.paste(checker(img), (x0, y0 + (cell - s) // 2))

    path = os.path.join(OUT_DIR, 'preview.png')
    canvas.save(path)
    print(f'  [OK] preview.png 对比图已生成')


def main():
    print('生成图标候选方案...')

    variants = []

    imgs_a = build_icon('icon_a_dot', 'dot')
    variants.append(('A  渐变边框 + 通知点', {im.width: im for im in imgs_a}))

    imgs_b = build_icon('icon_b_pure', 'pure')
    variants.append(('B  纯渐变边框（极简）', {im.width: im for im in imgs_b}))

    imgs_c = build_icon('icon_c_bolt', 'bolt', color=PURPLE,
                        bolt_color=DARK_GOLD)
    variants.append(('C  渐变边框 + 闪电', {im.width: im for im in imgs_c}))

    imgs_d = build_icon('icon_d_setup', 'download', color=BLUE)
    variants.append(('D  安装包专用（蓝色箭头）', {im.width: im for im in imgs_d}))

    make_preview(variants)
    print('完成！')


if __name__ == '__main__':
    main()
