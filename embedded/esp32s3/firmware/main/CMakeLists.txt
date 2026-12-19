idf_component_register(SRCS "node_main.c" "wifi_sta.c" "net_node.c" "sensors.c" "display.c"
                       INCLUDE_DIRS "."
                       PRIV_REQUIRES esp_wifi esp_netif esp_event esp_adc esp_lcd esp_timer nvs_flash driver)
