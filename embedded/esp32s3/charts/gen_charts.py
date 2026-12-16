# SPDX-License-Identifier: AGPL-3.0-or-later

#!/usr/bin/env python3
"""Generate SVG charts from the real measured Gullix/ESP32-S3 data."""
import os

OUT = os.path.dirname(os.path.abspath(__file__))

# ---- real measured data ----
# ESP32-S3 internal dynamic heap (from boot log): 276+21+32+7 KiB regions
INTERNAL_TOTAL_B = 282632 + 22308 + 32768 + 7884   # 345,592 B = 337.5 KiB
# measured via `get` over the control TCP / forwarded TCP
FREE_INTERNAL_4S   = 266543   # t=4s
FREE_INTERNAL_1707 = 266563   # t=1707s (28.4 min later, via Gullix QUIC forward)
FREE_TOTAL_4S      = 8619968
FREE_TOTAL_1707    = 8619988
PSRAM_TOTAL_MIB    = 8.0
PSRAM_FREE_B       = FREE_TOTAL_4S - FREE_INTERNAL_4S   # 8,353,425 B = 7.97 MiB

# binary sizes (bytes -> MiB)
bins = [
    ("ESP32-S3 固件\n(tdisplay-s3-node.bin)", 803312, "#2b6cb0"),
    ("gullix-init", 10814334, "#2b6cb0"),
    ("forwardctl\n(控制客户端)", 17857168, "#2b6cb0"),
    ("gullix-core\n(Go 核心)", 25100298, "#e05d44"),
]

def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")

def kib(b):
    return f"{b/1024:.0f} KiB"

def mib(b):
    return f"{b/1048576:.1f} MiB"

# ============ Chart 1: memory budget ============
used_internal = INTERNAL_TOTAL_B - FREE_INTERNAL_4S   # 79,049 B = 77.2 KiB
psram_used = int(PSRAM_TOTAL_MIB * 1048576) - PSRAM_FREE_B  # ~35 KiB reserved

def stacked_bar(x, y, w, h, segments, total_label):
    """segments = [(frac, label, color)]"""
    out = []
    cx = x
    total = sum(s[0] for s in segments)
    for frac, label, color in segments:
        bw = w * (frac / total)
        out.append(f'<rect x="{cx:.1f}" y="{y}" width="{bw:.1f}" height="{h}" fill="{color}"/>')
        if bw > 34:
            out.append(f'<text x="{cx+bw/2:.1f}" y="{y+h/2+4}" font-size="12" fill="#fff" text-anchor="middle" font-weight="bold">{esc(label)}</text>')
        cx += bw
    out.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="none" stroke="#444" stroke-width="1"/>')
    return out

svg1 = []
svg1.append(f'<svg xmlns="http://www.w3.org/2000/svg" width="720" height="240" font-family="Noto Sans CJK SC, Droid Sans Fallback, sans-serif">')
svg1.append('<rect width="720" height="240" fill="#ffffff"/>')
svg1.append('<text x="360" y="26" font-size="17" font-weight="bold" text-anchor="middle" fill="#222">ESP32-S3 实测内存账本（运行中的边端节点）</text>')
# internal bar
svg1.append('<text x="16" y="60" font-size="13" fill="#333">片内 SRAM 动态堆 · 共 337 KiB</text>')
svg1 += stacked_bar(16, 70, 560, 34, [
    (used_internal, f"已用 {kib(used_internal)}", "#e05d44"),
    (FREE_INTERNAL_4S, f"空闲 {kib(FREE_INTERNAL_4S)}", "#3fa34d"),
], "internal")
svg1.append(f'<text x="590" y="94" font-size="12" fill="#555">已用 {kib(used_internal)} ({used_internal*100//INTERNAL_TOTAL_B}%) · 空闲 {kib(FREE_INTERNAL_4S)} ({FREE_INTERNAL_4S*100//INTERNAL_TOTAL_B}%)</text>')
# psram bar
svg1.append('<text x="16" y="140" font-size="13" fill="#333">PSRAM · 共 8 MiB</text>')
svg1 += stacked_bar(16, 150, 560, 34, [
    (psram_used, "保留 ~34 KiB", "#e05d44"),
    (PSRAM_FREE_B, f"空闲 {mib(PSRAM_FREE_B)}", "#3fa34d"),
], "psram")
svg1.append(f'<text x="590" y="174" font-size="12" fill="#555">几乎全空闲 {mib(PSRAM_FREE_B)}</text>')
svg1.append('<text x="16" y="212" font-size="12" fill="#666">节点本体（WiFi + TCP/UDP + 屏驱动 + ADC + FreeRTOS）仅占 ~77 KiB 片内 SRAM，还有 ~260 KiB 富余；PSRAM 8 MiB 基本没动。</text>')
svg1.append('</svg>')
with open(os.path.join(OUT, "memory.svg"), "w") as f:
    f.write("\n".join(svg1))

# ============ Chart 2: heap stability over 28 min ============
W, H = 720, 300
x0, x1 = 60, 680
y0, y1 = 40, 250
# y-range for internal (zoom to show tiny change)
ilo, ihi = 266000, 267000
def ypos(v, lo, hi):
    return y1 - (v - lo) / (hi - lo) * (y1 - y0)
# x positions: t=4 and t=1707, linear
def xpos(t):
    return x0 + (t - 4) / (1707 - 4) * (x1 - x0)

svg2 = []
svg2.append(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" font-family="Noto Sans CJK SC, Droid Sans Fallback, sans-serif">')
svg2.append(f'<rect width="{W}" height="{H}" fill="#ffffff"/>')
svg2.append('<text x="360" y="26" font-size="17" font-weight="bold" text-anchor="middle" fill="#222">运行 28 分钟内存稳定（get 实测，含经 Gullix QUIC 转发）</text>')
# axes
svg2.append(f'<line x1="{x0}" y1="{y0}" x2="{x0}" y2="{y1}" stroke="#444" stroke-width="1"/>')
svg2.append(f'<line x1="{x0}" y1="{y1}" x2="{x1}" y2="{y1}" stroke="#444" stroke-width="1"/>')
# y ticks
for v in range(266000, 267001, 200):
    svg2.append(f'<line x1="{x0-4}" y1="{ypos(v,ilo,ihi):.1f}" x2="{x0}" y2="{ypos(v,ilo,ihi):.1f}" stroke="#444" stroke-width="1"/>')
    svg2.append(f'<text x="{x0-8}" y="{ypos(v,ilo,ihi)+4:.1f}" font-size="11" fill="#555" text-anchor="end">{v//1000}k</text>')
svg2.append('<text x="16" y="145" font-size="12" fill="#333" text-anchor="middle" transform="rotate(-90 16 145)">free_heap_internal (bytes)</text>')
# x ticks
for t in (4, 1707):
    svg2.append(f'<line x1="{xpos(t):.1f}" y1="{y1}" x2="{xpos(t):.1f}" y2="{y1+4}" stroke="#444"/>')
    svg2.append(f'<text x="{xpos(t):.1f}" y="{y1+18}" font-size="12" fill="#555" text-anchor="middle">{t}s</text>')
svg2.append('<text x="370" y="290" font-size="12" fill="#555" text-anchor="middle">运行时长</text>')
# line + points
p1 = (xpos(4), ypos(FREE_INTERNAL_4S, ilo, ihi))
p2 = (xpos(1707), ypos(FREE_INTERNAL_1707, ilo, ihi))
svg2.append(f'<line x1="{p1[0]:.1f}" y1="{p1[1]:.1f}" x2="{p2[0]:.1f}" y2="{p2[1]:.1f}" stroke="#2b6cb0" stroke-width="2"/>')
for (px, py), v in ((p1, FREE_INTERNAL_4S), (p2, FREE_INTERNAL_1707)):
    svg2.append(f'<circle cx="{px:.1f}" cy="{py:.1f}" r="5" fill="#2b6cb0"/>')
    svg2.append(f'<text x="{px:.1f}" y="{py-10:.1f}" font-size="12" fill="#2b6cb0" text-anchor="middle" font-weight="bold">{v:,}</text>')
svg2.append(f'<text x="690" y="60" font-size="11" fill="#555" text-anchor="end">波动仅 {FREE_INTERNAL_1707-FREE_INTERNAL_4S} 字节</text>')
svg2.append(f'<text x="690" y="80" font-size="11" fill="#555" text-anchor="end">free_heap_total 同步稳定: {FREE_TOTAL_4S:,} → {FREE_TOTAL_1707:,}</text>')
svg2.append('</svg>')
with open(os.path.join(OUT, "heap-stability.svg"), "w") as f:
    f.write("\n".join(svg2))

# ============ Chart 3: binary sizes (log scale) ============
W, H = 720, 340
bx = 250
bw_max = 380
def blog(b):
    import math
    return math.log10(b)
lo, hi = blog(803312), blog(25100298)
def bwidth(b):
    return (blog(b) - lo) / (hi - lo) * bw_max

svg3 = []
svg3.append(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" font-family="Noto Sans CJK SC, Droid Sans Fallback, sans-serif">')
svg3.append(f'<rect width="{W}" height="{H}" fill="#ffffff"/>')
svg3.append('<text x="360" y="26" font-size="17" font-weight="bold" text-anchor="middle" fill="#222">二进制体积对比（对数刻度）</text>')
svg3.append('<text x="360" y="46" font-size="12" fill="#666" text-anchor="middle">Go 核心比 MCU 固件大约 30 倍 —— 这是核心塞不进 ESP32 的直观原因之一</text>')
for i, (name, size, color) in enumerate(bins):
    y = 70 + i * 62
    bw = bwidth(size)
    svg3.append(f'<text x="{bx-10}" y="{y+16}" font-size="13" fill="#333" text-anchor="end">{esc(name)}</text>')
    svg3.append(f'<rect x="{bx}" y="{y}" width="{bw:.1f}" height="34" fill="{color}"/>')
    svg3.append(f'<text x="{bx+bw+8:.1f}" y="{y+22}" font-size="13" fill="#222" font-weight="bold">{mib(size)}</text>')
svg3.append('</svg>')
with open(os.path.join(OUT, "binary-sizes.svg"), "w") as f:
    f.write("\n".join(svg3))

print("generated:", sorted(os.listdir(OUT)))
