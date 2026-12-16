// SPDX-License-Identifier: AGPL-3.0-or-later

#include "sensors.h"
#include "esp_adc/adc_oneshot.h"
#include "esp_adc/adc_cali.h"
#include "esp_adc/adc_cali_scheme.h"
#include "esp_log.h"
#include "esp_check.h"

static const char *TAG = "sensor";
static adc_oneshot_unit_handle_t s_adc1;
static adc_cali_handle_t s_cali;
static bool s_cali_ok = false;
static bool s_ready = false;

esp_err_t sensors_init(void)
{
    adc_oneshot_unit_init_cfg_t init = {
        .unit_id = ADC_UNIT_1,
        .ulp_mode = ADC_ULP_MODE_DISABLE,
    };
    ESP_RETURN_ON_ERROR(adc_oneshot_new_unit(&init, &s_adc1), TAG, "new unit");

    adc_oneshot_chan_cfg_t chan = {
        .atten = ADC_ATTEN_DB_12,
        .bitwidth = ADC_BITWIDTH_12,
    };
    /* GPIO4 == ADC1_CH3 on ESP32-S3; T-Display S3 battery pin */
    ESP_RETURN_ON_ERROR(adc_oneshot_config_channel(s_adc1, ADC_CHANNEL_3, &chan), TAG, "config ch3");

    adc_cali_curve_fitting_config_t cali_cfg = {
        .unit_id = ADC_UNIT_1,
        .chan = ADC_CHANNEL_3,
        .atten = ADC_ATTEN_DB_12,
        .bitwidth = ADC_BITWIDTH_12,
    };
    if (adc_cali_create_scheme_curve_fitting(&cali_cfg, &s_cali) == ESP_OK) {
        s_cali_ok = true;
    } else {
        ESP_LOGW(TAG, "ADC calibration unavailable, raw-only estimate");
    }
    s_ready = true;
    return ESP_OK;
}

uint32_t sensors_battery_mv(void)
{
    if (!s_ready) {
        return 0;
    }
    int raw = 0;
    if (adc_oneshot_read(s_adc1, ADC_CHANNEL_3, &raw) != ESP_OK) {
        return 0;
    }
    int mv = 0;
    if (s_cali_ok && adc_cali_raw_to_voltage(s_cali, raw, &mv) == ESP_OK) {
        return (uint32_t)mv * CONFIG_NODE_BATTERY_DIVIDER;
    }
    /* fallback: 12dB attenuation ~= 0..3100mV over 12-bit full scale */
    return (uint32_t)(raw * 3100 / 4095) * CONFIG_NODE_BATTERY_DIVIDER;
}
