# Gullix 嵌入式项目 — 问题记录（全量）

> 记录时间：2026-12-14。涵盖从 ESP32-S3 固件、Gullix 内核、双节点转发到桌面客户端的全部问题。

---

## 一、当前阻塞（未解决）

### 问题 1：桌面核心连灯塔报"非法的挑战码格式"（版本回归）

- 现象：桌面客户端启动核心后，连灯塔反复失败，日志报：
  `身份验证请求失败: rpc error: code = Unknown desc = 非法的挑战码格式`
- 证据（关键对照）：
  - 旧版核心（commit c9ebc8c，2026-12-09 编译）：12-11 曾成功连上 3 座灯塔——"ymouse 的灯塔"、"沐沐的灯塔"、"Gullix-Lighthouse-Chengdu"（日志有"设备连接已建立"记录）。
  - 新版核心（commit e4890b8，2026-12-13 编译）：从 14:28 到 14:35 反复尝试，全部失败，报"非法的挑战码格式"。
- 根因判断：桌面客户端 12-13 这次更新引入了灯塔认证协议的回归/不兼容（挑战码格式对不上）。核心二进制在 `/opt/gullix/runtime/gullix-core`。
- 状态：**未解决，需作者修复**（或回退桌面客户端旧版核心）。这是值得上报作者的回归 bug。

### 问题 2：板子 WiFi "2580" 连不上

- 现象：S3 拔插后固件正常启动，但 WiFi 反复 `wifi: disconnected, retrying`，重试 60+ 秒仍连不上。
- 证据：本机 IP 从 10.18.117.248 变成了 10.59.32.221——整台电脑切换了网络，"2580" 热点不可达。
- 根因：热点 "2580"（大概率手机热点）关闭或电脑切网，不是板子问题（板子固件/射频正常，此前连上过 RSSI -38）。
- 状态：**已解决**（2026-12-14 电脑切回网络后，板子自动重连成功；TCP 8888 `get` 验证恢复，返回 free_heap_internal 266,303，uptime 462s）。

---

## 二、已解决的问题

### 问题 3：原始内核 vs 演化版内核签名不兼容
- 现象：原始 X140J/Gullix-core 的预编译二进制连灯塔报"签名核对失败！检测到身份伪造"。
- 根因：两个仓库的签名方案有代差——演化版（Gullix-Development-Team/Gullix）有 "bind peer signatures to QUIC sessions" 补丁，原始版没有。
- 解决：改用演化版仓库源码（gullix-source/Gullix-core-main）重新编译。

### 问题 4：灯塔接入审批"no online judge client"
- 现象：演化版内核连灯塔 scpu.top:5504 报"接入审批未完成: no online judge client"。
- 根因：灯塔对未注册节点触发人工审批，无人在线审批时自动拒绝。是运营侧闸门。
- 解决：走账号激活（用户已激活，username chengsheng）。当前被问题 1 的新错误替代。

### 问题 5：Go 下载极慢
- 现象：官方源 go.dev 下载 70MB 的 Go，速率仅 97 KB/s。
- 解决：换 golang.google.cn 镜像（962 KB/s，约 10 倍）；随后发现系统其实已装 Go 1.27.0（/usr/bin/go），无需下载。

### 问题 6：ESP-IDF 首次编译超时 + build 目录损坏
- 现象：hello_world 首次编译 600 秒超时，build 目录变成半成品，之后 idf.py 拒绝自动清理（"Refusing to automatically delete"）。
- 解决：`rm -rf build sdkconfig` 后重新 set-target + 后台编译（首次编译 ~5-10 分钟，用 background+notify，别用前台 600 秒上限）。

### 问题 7：IDF 5.4 API 变更（3 个编译错误）
- 现象：demo 首次编译报 3 个错误。
- 解决：
  1. ADC 校准：`adc_cali_line_fitting_config_t` 已改名 → `adc_cali_curve_fitting_config_t`，函数 `adc_cali_create_scheme_curve_fitting`（字段多了 chan）。
  2. `ESP_RETURN_ON_ERROR` 需要 `#include "esp_check.h"`。
  3. `-Werror=format-truncation`：snprintf 的 %s 可能溢出时被拒，用 `%.32s` 限宽。

### 问题 8：flash 模式 QIO 与默认 DIO 冲突
- 现象：sdkconfig 里 `CONFIG_ESPTOOLPY_FLASHMODE_QIO=y` 与 `CONFIG_ESPTOOLPY_FLASHMODE="dio"` 不一致。
- 解决：首次上电用 DIO（最兼容，几乎必能启动），删除 QIO 覆盖；确认能启动后再考虑换 QIO/OPI 提速。

### 问题 9：peer-permissions.json 的 CIDR bug（代码级发现）
- 现象：转发被拒"对端未获准在此地址和端口监听"，明明配了规则。
- 根因：`network` 字段写裸 IP（如 `127.0.0.1`）时，加载时 normalize 会转成 `/32` 但**转换结果被丢弃**，运行时 `AllowsForward` 用 `netip.ParsePrefix` 直接解析裸 IP 失败、规则被静默跳过。必须手写 CIDR（`127.0.0.1/32`）。
- 状态：**已解决**（写 CIDR）。这是真实的代码 bug，值得上报作者。

### 问题 10：转发授权方向搞反
- 现象：peer-permissions.json 配了但转发仍被拒。
- 根因：授权配在"接收转发请求"那一方，授权对象是"发起方"公钥。消费方 C 映射提供方 P 的服务：C 配置授权 P（forward_listen on rAddr + forward_dial on lAddr），P 配置授权 C（forward_dial on lAddr）。
- 解决：两边都配对称权限（监听 127.0.0.1/32 + 拨号 10.18.117.254/32）。

### 问题 11：进程清理坑（孤儿进程占端口）
- 现象：后台节点用 kill 杀后，新节点启动报 `bind: address already in use`。
- 根因：后台终端工具返回的 PID 是包装 shell，真正的 gullix-core 是它的子进程；杀 shell 会留下孤儿进程继续占端口。
- 解决：用 `pkill -x gullix-core`（精确进程名）杀。

### 问题 12：桌面客户端端口冲突
- 现象：桌面客户端"启动核心"失败，core.log 反复 `listen udp :5502: bind: address already in use`。
- 根因：我们手动测试搭的两个节点（网关 5502、客户端 5503）没停，桌面客户端自带核心也默认绑 5502，撞车。
- 解决：`pkill -x gullix-core` 停掉手动节点，释放端口。桌面客户端核心随后正常启动。

---

## 三、已澄清的误区（不是 bug，但要记住）

1. **Gullix 核心不能移植到 ESP32-S3**：核心是 Go（quic-go + gRPC + wireguard + zap），四堵硬墙——①Go 编译器无 Xtensa 裸机目标；②内存差两数量级（Go 运行时 MB 级 vs S3 片内 KB 级）；③依赖库在 TinyGo 下编不过（TLS/反射）；④TUN 需要 /dev/net/tun，裸机无对应物。正确路线是"边端桥接"，不是移植。
2. **ESP-NOW ≠ Gullix 的 P2P**：ESP-NOW 是近距离 ESP32 间直连（无 IP/无互联网/无打洞），Gullix 是跨公网 QUIC + NAT 打洞。两者解决不同问题，不能互相替代。
3. **Gullix 不用 libp2p，也没有 mDNS**：网页版 DeepSeek 给的"裁剪 libp2p、保留 mDNS"路线是错的。Gullix 实际依赖 quic-go + gRPC + pion/stun + wireguard，发现机制是灯塔（lighthouse），不是 mDNS。

---

## 四、无害的杂项

1. **CondaValueError 警告**（`CONDA_SHLVL is 1 but CONDA_PREFIX is unset`）：source esp-idf/export.sh 时偶发，不影响编译和运行。
2. **后台进程通知延迟**：某些后台构建任务的通知会迟到/过期，不影响结果（产物已生成）。
3. **"fatal: 需要一个单独的版本"**（git 警告）：IDF 仓库 git describe 失败，无碍编译。

---

## 附：当前环境状态快照

| 项 | 状态 |
|----|------|
| S3 板子 | 固件正常，WiFi "2580" 待重连（电脑已切回网络） |
| 桌面核心 | 运行中（5502/9000 绑定），灯塔认证失败（问题 1） |
| 账号 | 已激活，username chengsheng，设备"我的Linux电脑#chengsheng" |
| 手动测试节点 | 已全部停掉（避免端口冲突） |
| 文档 | WORKFLOW.md（流程）+ 本文件（问题）+ charts/（实测图） |
