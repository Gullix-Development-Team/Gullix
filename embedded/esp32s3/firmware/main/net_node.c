// SPDX-License-Identifier: AGPL-3.0-or-later

#include "net_node.h"
#include "sensors.h"
#include <string.h>
#include <sys/param.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "esp_log.h"
#include "esp_system.h"
#include "esp_heap_caps.h"
#include "esp_timer.h"
#include "lwip/sockets.h"
#include "lwip/netdb.h"

static const char *TAG = "net";

static void tcp_server_task(void *arg)
{
    int listen_sock = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
    if (listen_sock < 0) {
        ESP_LOGE(TAG, "tcp socket fail");
        vTaskDelete(NULL);
        return;
    }
    int opt = 1;
    setsockopt(listen_sock, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt));

    struct sockaddr_in addr = {
        .sin_family = AF_INET,
        .sin_port = htons(CONFIG_NODE_TCP_PORT),
        .sin_addr.s_addr = htonl(INADDR_ANY),
    };
    if (bind(listen_sock, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        ESP_LOGE(TAG, "tcp bind fail");
        close(listen_sock);
        vTaskDelete(NULL);
        return;
    }
    listen(listen_sock, 3);
    ESP_LOGI(TAG, "TCP server listening on :%d", CONFIG_NODE_TCP_PORT);

    for (;;) {
        struct sockaddr_storage cli;
        socklen_t clen = sizeof(cli);
        int c = accept(listen_sock, (struct sockaddr *)&cli, &clen);
        if (c < 0) {
            vTaskDelay(pdMS_TO_TICKS(100));
            continue;
        }
        ESP_LOGI(TAG, "client connected");

        char buf[256];
        for (;;) {
            int n = recv(c, buf, sizeof(buf) - 1, 0);
            if (n <= 0) {
                break;
            }
            buf[n] = 0;
            while (n > 0 && (buf[n - 1] == '\n' || buf[n - 1] == '\r')) {
                buf[--n] = 0;
            }

            char out[256];
            if (strcmp(buf, "get") == 0) {
                int64_t up_s = esp_timer_get_time() / 1000000;
                uint32_t bat = sensors_battery_mv();
                snprintf(out, sizeof(out),
                         "{\"uptime_s\":%lld,\"free_heap_total\":%u,\"free_heap_internal\":%u,\"battery_mv\":%u}\n",
                         (long long)up_s,
                         (unsigned)esp_get_free_heap_size(),
                         (unsigned)heap_caps_get_free_size(MALLOC_CAP_INTERNAL),
                         (unsigned)bat);
            } else if (strncmp(buf, "echo ", 5) == 0) {
                snprintf(out, sizeof(out), "%s\n", buf + 5);
            } else {
                snprintf(out, sizeof(out), "ERR unknown cmd '%.32s'. try: get | echo <text>\n", buf);
            }
            send(c, out, strlen(out), 0);
        }
        close(c);
        ESP_LOGI(TAG, "client disconnected");
    }
}

static void udp_task(void *arg)
{
    int s = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    if (s < 0) {
        ESP_LOGE(TAG, "udp socket fail");
        vTaskDelete(NULL);
        return;
    }
    struct sockaddr_in addr = {
        .sin_family = AF_INET,
        .sin_port = htons(CONFIG_NODE_UDP_PORT),
        .sin_addr.s_addr = htonl(INADDR_ANY),
    };
    if (bind(s, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
        ESP_LOGE(TAG, "udp bind fail");
        close(s);
        vTaskDelete(NULL);
        return;
    }
    ESP_LOGI(TAG, "UDP echo/keepalive on :%d", CONFIG_NODE_UDP_PORT);

    char buf[256];
    for (;;) {
        struct sockaddr_storage cli;
        socklen_t clen = sizeof(cli);
        int n = recvfrom(s, buf, sizeof(buf), 0, (struct sockaddr *)&cli, &clen);
        if (n <= 0) {
            continue;
        }
        char out[300];
        int len = snprintf(out, sizeof(out), "pong:");
        if (len < (int)sizeof(out) - 1) {
            int cp = MIN(n, (int)sizeof(out) - len - 1);
            memcpy(out + len, buf, cp);
            len += cp;
        }
        sendto(s, out, len, 0, (struct sockaddr *)&cli, clen);
    }
}

void net_node_start(void)
{
    xTaskCreate(tcp_server_task, "tcp_srv", 4096, NULL, 5, NULL);
    xTaskCreate(udp_task, "udp_echo", 3072, NULL, 5, NULL);
}
