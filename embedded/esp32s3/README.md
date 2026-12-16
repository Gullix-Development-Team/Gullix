# ESP32-S3 × Gullix 边端桥接（Edge Node Bridge）

让没有公网 IP 的 ESP32-S3 设备，通过 Gullix P2P 网络被可信的远端访问和控制。

> 一句话原理：S3 跑轻量 TCP/UDP 服务（边端），Gullix 核心跑在 Linux 主机上（桥接），远端经 QUIC 隧道直连 S3。

---

## 为什么要桥接，而不是把 Gullix 移植到 S3

Gullix 核心是 Go 写的，**移植不到 ESP32-S3**——四堵墙：①Go 编译器无 Xtensa 裸机目标 ②内存差两数量级（Go 运行时 MB 级 vs S3 片内 512KB）③quic-go/gRPC 在 TinyGo 下编不过 ④TUN 需要内核设备。正确姿势是"边端桥接"。

---

## 架构

![架构图](charts/architecture.svg)

数据流：本地应用 → 客户端节点（127.0.0.1:8888）→ QUIC 隧道 → 网关节点 → S3（10.x.x.x:8888）。

> ⚠️ 安全边界：S3 的 TCP 8888 / UDP 8889 是局域网内无认证的裸服务，仅限可信局域网访问。跨公网访问必须经 Gullix 转发授权（白名单 + peer 权限），切勿把板子直接暴露到公网。

---

## 快速开始

### 方式一：只跑 S3 边端节点（3 步，最快看到效果）

不用 Gullix，先让板子本身成为可访问的节点。

```bash
# 1. 烧录固件（源码在 firmware/ 目录，需 ESP-IDF v5.4）
cd firmware
source ~/esp/esp-idf/export.sh
idf.py set-target esp32s3
idf.py menuconfig          # 填 WiFi 的 SSID/密码
idf.py -p /dev/ttyACM0 flash monitor   # 看日志拿板子 IP

# 2. 板子连上 WiFi 后，日志打印 "station IP: x.x.x.x"

# 3. 同一 WiFi 下任意机器访问
nc <板子IP> 8888          # 发 get → 回 JSON；发 echo x → 回 x
echo hi | nc -u <板子IP> 8889   # UDP 回 pong:hi
```

硬件：LILYGO T-Display S3（ESP32-S3R8，16MB flash，8MB OPI PSRAM）。关键坑：GPIO15 是外设电源使能，固件里已处理。

### 方式二：接 Gullix 实现跨公网远程访问

**简单路径（推荐，走官方桌面客户端）**：
1. 安装 Gullix 桌面客户端（官网 2t2t.top）
2. 注册账号并激活设备
3. 在客户端把 S3 的 8888 端口声明为转发服务
4. 远端设备在客户端映射该服务到本地端口，即可访问

> ⚠️ 当前桌面客户端 12-13 更新后连灯塔报"非法的挑战码格式"（认证回归），此路径暂时不可用，详见 LIGHTHOUSE.md。

**已验证路径（手动双节点，实机跑通的完整流程）**：
见 [WORKFLOW.md](WORKFLOW.md) 第 3~5 节。核心步骤：编译演化版内核 → 初始化网关/客户端两节点 → 白名单互信 + 权限授权 → `forwardctl` 映射 → 访问。

---

## 实测数据（真机）

![内存账本](charts/memory.svg) ![内存稳定](charts/heap-stability.svg)

![二进制体积](charts/binary-sizes.svg)

| 指标 | 实测值 |
|------|--------|
| 片内 SRAM 总量 / 节点占用 / 空闲 | 337 / 77 / 260 KiB |
| PSRAM | 8 MiB，空闲 ~7.97 MiB |
| free_heap_internal 波动（28 分钟）| +20 字节（零增长）|
| WiFi RSSI / 连接耗时 | -38 dBm / 3.6 s |
| S3 固件 vs gullix-core 体积 | 0.77 vs 23.9 MiB |

---

## 关键发现（代码级）

1. **peer-permissions.json 的 CIDR bug**：`network` 必须写 `127.0.0.1/32` 这种 CIDR，裸 IP 会被加载时接受但运行时静默失效。
2. **灯塔认证回归**：桌面客户端 12-13 更新后连灯塔报"非法的挑战码格式"（旧核心 12-11 能连 8 座灯塔），详见 LIGHTHOUSE.md。

---

## 目录结构（提交源码后）

```
├── README.md            # 本文件
├── README_EN.md         # 英文版
├── WORKFLOW.md          # 完整工作流
├── ISSUES.md            # 全量问题记录
├── LIGHTHOUSE.md        # 灯塔诊断（含日志）
├── gen_arch.py          # 架构图生成脚本
├── firmware/            # S3 固件源码（ESP-IDF 工程）
└── charts/              # 实测数据图（SVG）+ 生成脚本（forwardctl 在 Gullix 仓库 cmd/forwardctl/）
```

---

## 状态

| 项 | 状态 |
|----|------|
| S3 边端节点 | ✅ 完成 |
| 两节点 QUIC 直连 + 转发 | ✅ 完成（端到端验证）|
| 账号激活 | ✅ 完成 |
| 灯塔接入 | ⚠️ 待作者修复认证回归 |
