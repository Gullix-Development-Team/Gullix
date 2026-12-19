# ESP32-S3 × Gullix Edge Node Bridge

Expose an ESP32-S3 device (no public IP) to trusted remote peers over the Gullix P2P network.

> The idea in one line: the S3 runs a lightweight TCP/UDP service (the edge); the Gullix core (Go) runs on a Linux host (the bridge); remote peers reach the S3 through a QUIC tunnel.

---

## Why bridge instead of porting Gullix to the S3

Gullix's core is written in Go and **cannot be ported to the ESP32-S3** — four hard walls:

1. **Compiler**: the Go toolchain has no bare-metal Xtensa target (TinyGo is a different runtime)
2. **Memory**: the Go runtime starts at 1–2 MB and quic-go/gRPC add tens of MB; the S3 has 512 KB of SRAM
3. **Dependencies**: quic-go / gRPC / zap won't compile under TinyGo (they need full TLS + reflection)
4. **TUN**: needs a `/dev/net/tun` kernel device, which bare-metal lacks

So the right approach is an **edge-node bridge**: the S3 is a lightweight node, the core runs on a Linux host.

---

## Architecture

![Architecture](charts/architecture.svg)

Data flow: local app → client node (127.0.0.1:8888) → QUIC tunnel → gateway node → S3 (10.x.x.x:8888).

> ⚠️ Security boundary: the S3's TCP 8888 / UDP 8889 are unauthenticated bare services, LAN-only. Cross-internet access must go through Gullix forwarding authorization (whitelist + peer permissions). Do not expose the board directly to the public internet.

---

## Quick Start

### Option 1: S3 edge node only (3 steps, fastest)

No Gullix needed — get the board serving first.

```bash
# 1. Flash the firmware (source in firmware/, needs ESP-IDF v5.4)
cd firmware
source ~/esp/esp-idf/export.sh
idf.py set-target esp32s3
idf.py menuconfig          # set your WiFi SSID/password
idf.py -p /dev/ttyACM0 flash monitor   # watch the log for the board's IP

# 2. After WiFi connects, the log prints "station IP: x.x.x.x"

# 3. From any machine on the same WiFi:
nc <board-ip> 8888          # send "get" -> JSON; send "echo hi" -> "hi"
echo hi | nc -u <board-ip> 8889   # UDP replies "pong:hi"
```

Hardware: LILYGO T-Display S3 (ESP32-S3R8, 16 MB flash, 8 MB OPI PSRAM). Note: GPIO15 is the peripheral power enable — already handled in the firmware.

### Option 2: Bridge into Gullix for remote access

**Simple path (recommended, via the official desktop client)**:
1. Install the Gullix desktop client (2t2t.top)
2. Register and activate your device
3. Declare the S3's 8888 port as a forwarded service in the client
4. Remote peers map that service to a local port and access it

> ⚠️ The desktop client's 12-13 update broke lighthouse auth ("非法的挑战码格式" / illegal challenge code format) — a regression. This path is temporarily unavailable; see LIGHTHOUSE.md.

**Verified path (manual two-node, tested end-to-end)**:
See [WORKFLOW.md](WORKFLOW.md) sections 3–5. Summary: build the evolved core → init gateway + client nodes → whitelist + peer permissions → map via `forwardctl` → access.

---

## Measured data (real hardware)

![Memory budget](charts/memory.svg) ![Heap stability](charts/heap-stability.svg)

![Binary sizes](charts/binary-sizes.svg)

| Metric | Measured |
|--------|----------|
| Internal SRAM total / used / free | 337 / 77 / 260 KiB |
| PSRAM | 8 MiB, ~7.97 MiB free |
| free_heap_internal drift (28 min) | +20 bytes (zero growth) |
| WiFi RSSI / connect time | -38 dBm / 3.6 s |
| S3 firmware vs gullix-core size | 0.77 vs 23.9 MiB |

---

## Key findings (code level)

1. **peer-permissions.json CIDR bug**: the `network` field must use CIDR notation (`127.0.0.1/32`). A bare IP is accepted at load time but silently fails the runtime check (`netip.ParsePrefix`).
2. **Lighthouse auth regression**: the desktop client's 12-13 update broke lighthouse auth with "illegal challenge code format" (the older core connected to 8 lighthouses on 12-11). See LIGHTHOUSE.md.

---

## Directory structure

```
├── README.md            # this file (Chinese)
├── README_EN.md         # this file (English)
├── WORKFLOW.md          # full workflow
├── ISSUES.md            # all issues log
├── LIGHTHOUSE.md        # lighthouse diagnosis (with logs)
├── gen_arch.py          # architecture diagram generator
├── firmware/            # S3 firmware source (ESP-IDF project)
└── charts/              # measured-data charts (SVG) + generator (forwardctl lives in the Gullix repo at cmd/forwardctl/)
```

---

## Status

| Item | Status |
|------|--------|
| S3 edge node | ✅ Done |
| Two-node QUIC link + forwarding | ✅ Done (verified end-to-end) |
| Account activation | ✅ Done |
| Lighthouse access | ⚠️ Awaiting author fix for the auth regression |
