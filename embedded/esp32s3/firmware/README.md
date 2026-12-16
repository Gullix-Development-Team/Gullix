# tdisplay-s3-node

Gullix 嵌入式方向第 0 档 demo：LILYGO T-Display S3 作为"可被远程访问的边端节点"。
目标是先跑通"远端通过 TCP/UDP 访问和控制一块 ESP32-S3"，为后续接 Gullix 的 forward 做铺垫。

## 功能
- WiFi station，连上后打印 IP（SSID/密码在 menuconfig 里配）
- TCP 服务器（默认 8888）：文本协议 `get`（返回 JSON 状态）/ `echo <text>`
- UDP 回显/保活（默认 8889）：收到即回 `pong:<原文>`
- 电池电压读取（GPIO4，ADC1_CH3，2:1 分压，插 USB 时读不到）
- ST7789 屏显示状态（当前为纯色块证明屏工作，文字渲染待板到货后补）

## 构建与烧录
    source ~/esp/esp-idf/export.sh
    idf.py set-target esp32s3
    idf.py menuconfig        # 进 "T-Display S3 Node" 填 WiFi SSID/密码
    idf.py build
    idf.py -p /dev/ttyACM0 flash monitor

## 验证
同一 WiFi 下：
    nc <板子IP> 8888
    发 get  → 回 {"uptime_s":...,"free_heap":...,"battery_mv":...}
    echo -n hello | nc -u <板子IP> 8889  → 回 pong:hello

## 待办（板到货后）
1. 屏上补真文字渲染（IP + 状态），当前是色块
2. 核对 ST7789 的 inverson / RGB 顺序 / x offset（35）是否与实板一致
3. 电池分压系数实测校准
4. 接 Gullix core 的 forward，把 8888 端口映射给远端可信设备
