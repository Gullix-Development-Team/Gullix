# Gullix 嵌入式边端桥接 — 完整工作流

> 目标：让 ESP32-S3（无公网 IP）上的服务能被远端通过 Gullix 的 P2P 网络访问。
> 架构：S3 当边端节点，Gullix 核心跑在 Linux 主机上做桥接，远端经 QUIC 转发访问 S3。

---

## 0. 核心结论（先记住，别走回头路）

- **Gullix 核心是 Go 写的，不能移植到 ESP32-S3**（四堵墙：无编译器目标 / 内存差两数量级 / quic-go+gRPC+zap 编不过 / TUN 无对应物）。ESP-NOW 也不是替代品，它只是近距离板间直连，跟 Gullix 的跨公网打洞是两回事。
- 正确路线：**S3 做边端节点（TCP/UDP 服务），Gullix 核心跑在 Linux 主机，两者局域网相连，远端经 Gullix 转发访问 S3。**
- 必须用**演化版仓库**（Gullix-Development-Team/Gullix），不能用原始版 X140J/Gullix-core——原始版签名与现灯塔不兼容，连灯塔报"签名核对失败"。

---

## 1. 账号服务（唯一还没走通的一环）

- 门户：https://2t2t.top/account/dashboard （登录页，标题"账号与终端管理"）
- 作用：注册账号 → 拿激活 Key → 管理设备与激活 Key → 账号服务下发灯塔候选池
- 我们卡住的"灯塔接入审批"（no online judge client）的钥匙大概率在这里：设备激活后才有灯塔权限
- 激活命令（演化版 init）：`gullix-init --account activate`（激活 Key 从 stdin 读）

---

## 2. S3 边端固件（已完成，真机验证）

- 工程：`~/gullix_ws/esp32s3-prep/tdisplay-s3-node`（ESP-IDF v5.4.1，目标 esp32s3）
- 功能：WiFi station + TCP 8888（get/echo）+ UDP 8889（pong）+ 电池 ADC + ST7789 屏
- 板子：LILYGO T-Display S3（ESP32-S3R8，16MB flash，8MB OPI PSRAM）
  - MAC d8:85:ac:cf:c2:64，IP 10.18.117.254（WiFi "2580"）
- 关键坑：GPIO15 是外设电源使能，必须拉高；电池 ADC 插 USB 时读不到真实值
- 实测内存：片内 SRAM 约 336KB 总量，节点本体占用约 76KB，剩约 260KB；PSRAM 8MB 基本全空
- 引脚/自检见 `~/gullix_ws/esp32s3-prep/T-Display-S3-pinout.md`

---

## 3. 编译演化版内核

```bash
export GOPROXY=https://goproxy.cn,direct   # 国内镜像，比官方快 10 倍
cd ~/gullix_ws/Gullix/gullix-source/Gullix-core-main
go build -o gullix-core .           # 核心节点
go build -o gullix-init ./cmd/init  # 初始化器
go build -o forwardctl ./cmd/forwardctl  # 控制客户端（自己写的）
```

- Go 1.27 在 `/usr/bin/go`（系统自带），GOMODCACHE 在 `~/go/pkg/mod`
- 演化版 init 用法：`gullix-init -dir <dataDir> -name <name>`（原始版的 `-name/-port` 是另一个二进制）

---

## 4. 搭建两个节点

### 网关节点 esp32s3-gw（提供方，声明 S3 服务）
- 目录：`~/gullix_ws/Gullix/gullix-source/Gullix-core-main`（端口 5502）
- 公钥：`d2361189331800ad02797cebeaed09a4169db929bc6528669159ccd63f02cf5f`
- `config/forward` 声明 S3 服务：
  ```json
  {"esp32s3-gw|10.18.117.254:8888|tcp": {"name":"...","notice":"...","lAddr":"10.18.117.254:8888","proto":"tcp"}}
  ```

### 客户端节点 esp32s3-client（消费方，映射服务到本地端口）
- 目录：`~/gullix_ws/gullix-client`（端口 5503，CoreGRPCAddr 127.0.0.1:9001）
- 公钥：`d5dfe5a3456bd631f4c30af025c899c74ae148774840500c1b2d28f1792d2086`
- `config/autoconn`：`127.0.0.1:5502 = esp32s3-gw`
- `config/core.ini` 的 `[LighthouseConfig] AutoConnect` 必须 true（否则 autoconn 被忽略）

### 互信（白名单）
- 网关 whitelist 加客户端公钥；客户端 whitelist 加网关公钥（每行 `pubkey = note`）

### 运行
```bash
cd <节点目录> && /path/to/gullix-core   # 后台常驻
```

---

## 5. 端口转发（TCP+UDP 均验证通过）

客户端把网关声明的 S3 服务映射到本地端口：

```bash
./forwardctl -dir ~/gullix_ws/gullix-client \
  -target esp32s3-gw \
  -forward "esp32s3-gw|10.18.117.254:8888|tcp" \
  -listen 127.0.0.1:8888
```

数据流：本地应用 → 客户端 127.0.0.1:8888 → QUIC 隧道 → 网关拨号 10.18.117.254:8888 → S3。

验证：`nc 127.0.0.1 8888` 发 `get` 回 S3 真实 JSON，发 `echo x` 回 x；UDP 8889 发任意回 `pong:`。

---

## 6. 必踩的坑

1. **peer-permissions.json 的 CIDR bug**：`network` 必须写 CIDR（`127.0.0.1/32`）。裸 IP 会被加载时接受（normalize 转成 /32 但结果被丢弃），运行时 `AllowsForward` 用 `netip.ParsePrefix` 解析裸 IP 失败、规则静默失效。症状：转发被拒"对端未获准在此地址和端口监听"。
2. **授权方向**：授权配在"接收转发请求"那一方的 `peer-permissions.json`，授权对象是"发起方"公钥。消费方 C 映射提供方 P 的服务（rAddr 本地监听、lAddr 远端目标）：
   - C 的配置授权 P：`forward_listen` on rAddr + `forward_dial` on lAddr
   - P 的配置授权 C：`forward_dial` on lAddr
3. **进程清理**：后台节点用 `pkill -x gullix-core`（精确进程名）杀，杀后台终端工具返回的 PID 会留下孤儿进程占端口，下次启动报 `bind: address already in use`。

4. **桌面客户端端口冲突**：官方桌面客户端（Flutter 应用，数据目录 `~/.local/share/top.t2t.gullix.gullix_desktop/Gullix`）自带内核，也默认绑 5502。手动测试节点没停就启动桌面客户端，其核心会报 `listen udp :5502: bind: address already in use` 退出（日志在数据目录 logs/core.log）。先 `pkill -x gullix-core` 释放端口再启动。

另外：配置改动后要**两个节点都重启**（配置只在启动时加载，且 autoconn 只在启动时触发）。

---

## 实测数据（可视化，均为真机测得）

数据来源：S3 启动日志、`get` 命令返回值（本地直连 + 经 Gullix QUIC 转发）、编译产物体积。

![图1 ESP32-S3 内存账本](charts/memory.svg)

![图2 运行 28 分钟内存稳定](charts/heap-stability.svg)

![图3 二进制体积对比](charts/binary-sizes.svg)

| 指标 | 实测值 | 说明 |
|------|--------|------|
| 片内 SRAM 动态堆总量 | ~337 KiB | boot 日志 276+21+32+7 KiB 四段 |
| 节点本体占用 | ~77 KiB（23%）| WiFi + TCP/UDP + 屏驱动 + ADC + FreeRTOS 全部算上 |
| 片内空闲 | ~260 KiB | get 返回 free_heap_internal |
| PSRAM | 8 MiB，空闲 ~7.97 MiB | 几乎没动 |
| free_heap_internal 波动 | 266,543 → 266,563（+20 字节）| 4s → 1707s，28 分钟零增长 |
| WiFi RSSI | -38 dBm | 信号很强 |
| WiFi 连接耗时 | ~3.6 s | boot → connected (3572 ms) |
| S3 固件体积 | 0.77 MiB | tdisplay-s3-node.bin |
| gullix-core 体积 | 23.9 MiB | 约 31 倍于固件，核心塞不进 MCU 的直观证据 |

---

## 7. 当前状态与下一步

已跑通：
- S3 边端节点（TCP/UDP 服务）
- 演化版内核编译 + 两节点 QUIC 直连 + 双向认证
- TCP/UDP 端口转发端到端数据验证

未完成：
- 灯塔接入（需账号激活 + 审批）→ 注册 2t2t.top 账号 → 拿激活 Key → `gullix-init --account activate` → 过审批

下一步：
1. 注册账号、激活设备，打通灯塔（这是跨公网远程访问的最后一块）
2. 把节点公钥发给作者，问清审批/激活流程
3. 打通后：远端设备即可经 Gullix 访问 S3，完成完整闭环

---

## 附：相关文件位置

| 内容 | 路径 |
|------|------|
| S3 固件工程 | ~/gullix_ws/esp32s3-prep/tdisplay-s3-node |
| S3 引脚参考 | ~/gullix_ws/esp32s3-prep/T-Display-S3-pinout.md |
| 演化版内核源码 | ~/gullix_ws/Gullix/gullix-source/Gullix-core-main |
| 网关节点数据 | ~/gullix_ws/Gullix/gullix-source/Gullix-core-main/config |
| 客户端节点数据 | ~/gullix_ws/gullix-client/config |
| 控制客户端源码 | ~/gullix_ws/Gullix/gullix-source/Gullix-core-main/cmd/forwardctl |
