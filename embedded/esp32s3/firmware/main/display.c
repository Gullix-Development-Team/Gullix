// SPDX-License-Identifier: AGPL-3.0-or-later

#include "display.h"
#include <string.h>
#include "freertos/FreeRTOS.h"
#include "esp_log.h"
#include "esp_check.h"
#include "esp_heap_caps.h"
#include "driver/gpio.h"
#include "driver/ledc.h"
#include "esp_lcd_panel_io.h"
#include "esp_lcd_panel_ops.h"
#include "esp_lcd_panel_st7789.h"

static const char *TAG = "disp";

#define LCD_PWR_EN 15
#define LCD_RST     5
#define LCD_CS      6
#define LCD_DC      7
#define LCD_WR      8
#define LCD_BL     38
#define LCD_H      320
#define LCD_W      170
#define LCD_X_GAP   35   /* (240 - 170) / 2, ST7789 is 240-wide */

static esp_lcd_panel_handle_t s_panel;

static void backlight_init(void)
{
    ledc_timer_config_t t = {
        .speed_mode = LEDC_LOW_SPEED_MODE,
        .duty_resolution = LEDC_TIMER_8_BIT,
        .timer_num = LEDC_TIMER_0,
        .freq_hz = 5000,
        .clk_cfg = LEDC_AUTO_CLK,
    };
    ledc_timer_config(&t);

    ledc_channel_config_t c = {
        .gpio_num = LCD_BL,
        .speed_mode = LEDC_LOW_SPEED_MODE,
        .channel = LEDC_CHANNEL_0,
        .timer_sel = LEDC_TIMER_0,
        .duty = 255,
        .hpoint = 0,
    };
    ledc_channel_config(&c);
}

esp_err_t display_init(void)
{
    /* GPIO15 is the peripheral power rail enable — must be HIGH first. */
    gpio_config_t pwr = {
        .pin_bit_mask = 1ULL << LCD_PWR_EN,
        .mode = GPIO_MODE_OUTPUT,
    };
    ESP_RETURN_ON_ERROR(gpio_config(&pwr), TAG, "gpio pwr config");
    gpio_set_level(LCD_PWR_EN, 1);

    backlight_init();

    esp_lcd_i80_bus_handle_t i80_bus = NULL;
    esp_lcd_i80_bus_config_t bus_cfg = {
        .dc_gpio_num = LCD_DC,
        .wr_gpio_num = LCD_WR,
        .clk_src = LCD_CLK_SRC_DEFAULT,
        .data_gpio_nums = {39, 40, 41, 42, 45, 46, 47, 48},
        .bus_width = 8,
        .max_transfer_bytes = LCD_W * 2 * 2 + 8,   /* one row = LCD_W*2; 2x headroom, raise if drawing larger regions */
    };
    ESP_RETURN_ON_ERROR(esp_lcd_new_i80_bus(&bus_cfg, &i80_bus), TAG, "i80 bus");

    esp_lcd_panel_io_handle_t io = NULL;
    esp_lcd_panel_io_i80_config_t io_cfg = {
        .cs_gpio_num = LCD_CS,
        .pclk_hz = 10 * 1000 * 1000,
        .trans_queue_depth = 10,
        .on_color_trans_done = NULL,
        .user_ctx = NULL,
        .lcd_cmd_bits = 8,
        .lcd_param_bits = 8,
        .dc_levels = {
            .dc_idle_level = 0,
            .dc_cmd_level = 0,
            .dc_dummy_level = 0,
            .dc_data_level = 1,
        },
        .flags = {
            .swap_color_bytes = 0,
        },
    };
    ESP_RETURN_ON_ERROR(esp_lcd_new_panel_io_i80(i80_bus, &io_cfg, &io), TAG, "panel io");

    esp_lcd_panel_dev_config_t panel_cfg = {
        .reset_gpio_num = LCD_RST,
        .rgb_ele_order = LCD_RGB_ELEMENT_ORDER_RGB,
        .bits_per_pixel = 16,
    };
    ESP_RETURN_ON_ERROR(esp_lcd_new_panel_st7789(io, &panel_cfg, &s_panel), TAG, "st7789 panel");

    ESP_RETURN_ON_ERROR(esp_lcd_panel_reset(s_panel), TAG, "panel reset");
    ESP_RETURN_ON_ERROR(esp_lcd_panel_init(s_panel), TAG, "panel init");
    ESP_RETURN_ON_ERROR(esp_lcd_panel_invert_color(s_panel, true), TAG, "panel invert");
    ESP_RETURN_ON_ERROR(esp_lcd_panel_set_gap(s_panel, LCD_X_GAP, 0), TAG, "panel gap");
    ESP_RETURN_ON_ERROR(esp_lcd_panel_disp_on_off(s_panel, true), TAG, "panel on");

    ESP_LOGI(TAG, "display initialized");
    return ESP_OK;
}

/* Minimal proof-of-life: fill the panel with a color derived from the text.
 * Real text rendering (font table) is a follow-up once hardware is in hand. */
void display_show_status(const char *line1, const char *line2)
{
    if (!s_panel) {
        return;
    }
    uint16_t color = 0x001F; /* blue fallback */
    if (line1 || line2) {
        uint32_t h = 5381;
        for (const char *p = line1; p && *p; p++) {
            h = h * 33 + (unsigned char)*p;
        }
        for (const char *p = line2; p && *p; p++) {
            h = h * 33 + (unsigned char)*p;
        }
        color = (uint16_t)(h & 0xFFFF);
    }

    uint16_t *row = heap_caps_malloc(LCD_W * sizeof(uint16_t), MALLOC_CAP_DMA);
    if (!row) {
        return;
    }
    for (int i = 0; i < LCD_W; i++) {
        row[i] = color;
    }
    for (int y = 0; y < LCD_H; y++) {
        esp_lcd_panel_draw_bitmap(s_panel, 0, y, LCD_W, y + 1, row);
    }
    free(row);
}
