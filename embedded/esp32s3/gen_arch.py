# SPDX-License-Identifier: AGPL-3.0-or-later

#!/usr/bin/env python3
"""Generate the architecture/data-flow diagram SVG for the README."""
import os
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "charts")

W, H = 960, 400

def box(x, y, w, h, title, lines, fill="#eef4fb", stroke="#2b6cb0"):
    o = [f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="10" fill="{fill}" stroke="{stroke}" stroke-width="2"/>']
    o.append(f'<text x="{x+w/2}" y="{y+26}" font-size="15" font-weight="bold" fill="#1a365d" text-anchor="middle">{title}</text>')
    for i, ln in enumerate(lines):
        o.append(f'<text x="{x+w/2}" y="{y+48+i*18}" font-size="12" fill="#334155" text-anchor="middle">{ln}</text>')
    return "\n".join(o)

def arrow(x1, y1, x2, y2, color="#e05d44"):
    return (f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color}" stroke-width="3" marker-end="url(#arr)"/>')

svg = []
svg.append(f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{H}" font-family="Noto Sans CJK SC, Droid Sans Fallback, sans-serif">')
svg.append(f'<rect width="{W}" height="{H}" fill="#ffffff"/>')
svg.append('<defs><marker id="arr" markerWidth="10" markerHeight="10" refX="9" refY="3" orient="auto"><path d="M0,0 L9,3 L0,6 Z" fill="#e05d44"/></marker></defs>')
svg.append('<text x="480" y="30" font-size="19" font-weight="bold" text-anchor="middle" fill="#1a365d">Gullix 边端桥接 · 数据流架构（已实机验证）</text>')

# five boxes on one row
bw, bh = 168, 92
y = 70
xs = [20, 220, 420, 620, 800]
# box 1: local app
svg.append(box(xs[0], y, bw, bh, "本地应用", ["nc / Python", "连接 127.0.0.1:8888"], fill="#f0fdf4", stroke="#16a34a"))
# box 2: client node
svg.append(box(xs[1], y, bw, bh, "客户端节点", ["esp32s3-client", "QUIC :5503", "消费方·映射服务"], fill="#eef4fb", stroke="#2b6cb0"))
# box 3: quic tunnel
svg.append(box(xs[2], y, bw, bh, "QUIC 隧道", ["加密传输", "P2P 直连 / 打洞"], fill="#fef3c7", stroke="#d97706"))
# box 4: gateway node
svg.append(box(xs[3], y, bw, bh, "网关节点", ["esp32s3-gw", "QUIC :5502", "提供方·声明服务"], fill="#eef4fb", stroke="#2b6cb0"))
# box 5: s3 board
svg.append(box(xs[4], y, bw, bh, "ESP32-S3 板子", ["TCP 8888 / UDP 8889", "10.x.x.x", "WiFi <SSID>"], fill="#f0fdf4", stroke="#16a34a"))

# arrows (bidirectional data flow)
cy = y + bh/2
svg.append(arrow(xs[0]+bw, cy, xs[1], cy))
svg.append(arrow(xs[1]+bw, cy, xs[2], cy))
svg.append(arrow(xs[2]+bw, cy, xs[3], cy))
svg.append(arrow(xs[3]+bw, cy, xs[4], cy))
svg.append(arrow(xs[1], cy+20, xs[0]+bw, cy+20))
svg.append(arrow(xs[2], cy+20, xs[1]+bw, cy+20))
svg.append(arrow(xs[3], cy+20, xs[2]+bw, cy+20))
svg.append(arrow(xs[4], cy+20, xs[3]+bw, cy+20))
svg.append(f'<text x="480" y="{cy+42}" font-size="12" fill="#e05d44" text-anchor="middle">双向数据流（已验证 get / echo / pong 端到端往返）</text>')

# bottom: lighthouse + blocked note
svg.append(box(20, 270, 340, 92, "灯塔 scpu.top:5504", ["发现 / 中继（跨公网）", "当前阻塞：非法的挑战码格式", "（桌面客户端 12-13 回归）"], fill="#fef2f2", stroke="#dc2626"))
svg.append(box(600, 270, 340, 92, "账号服务 2t2t.top", ["账号激活 ✓（<账号>）", "下发灯塔候选池", "8 座灯塔（12-11 实测连上）"], fill="#f0fdf4", stroke="#16a34a"))
svg.append(arrow(360, 316, 600, 316))
svg.append('<text x="480" y="386" font-size="11" fill="#64748b" text-anchor="middle">局域网路径（S3→网关→客户端）已跑通；跨公网路径（经灯塔）待作者修复认证回归</text>')
svg.append('</svg>')

with open(os.path.join(OUT, "architecture.svg"), "w") as f:
    f.write("\n".join(svg))
print("generated architecture.svg")
