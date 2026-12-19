// SPDX-License-Identifier: AGPL-3.0-or-later

#include <stdio.h>
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "esp_log.h"
#include "esp_netif.h"
#include "wifi_sta.h"
#include "net_node.h"
#include "sensors.h"
#include "display.h"

static const char *TAG = "main";

void app_main(void)
{
    ESP_LOGI(TAG, "T-Display S3 node boot");

    ESP_ERROR_CHECK(wifi_sta_init());
    if (!wifi_sta_wait_connected(30000)) {
        ESP_LOGW(TAG, "WiFi not connected within 30s; services start anyway, WiFi keeps retrying");
    }

    char ipstr[32] = "?";
    esp_netif_t *netif = esp_netif_get_handle_from_ifkey("WIFI_STA_DEF");
    if (netif) {
        esp_netif_ip_info_t ip;
        if (esp_netif_get_ip_info(netif, &ip) == ESP_OK) {
            snprintf(ipstr, sizeof(ipstr), IPSTR, IP2STR(&ip.ip));
        }
    }
    ESP_LOGI(TAG, "station IP: %s", ipstr);

    if (sensors_init() != ESP_OK) {
        ESP_LOGW(TAG, "sensor init failed, continuing");
    }
    if (display_init() != ESP_OK) {
        ESP_LOGW(TAG, "display init failed, continuing");
    } else {
        display_show_status(ipstr, "Gullix edge node");
    }

    net_node_start();
    ESP_LOGI(TAG, "node ready");
}
