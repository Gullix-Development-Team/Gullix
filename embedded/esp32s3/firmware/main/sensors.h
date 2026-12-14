// SPDX-License-Identifier: AGPL-3.0-or-later

#pragma once
#include <stdint.h>
#include "esp_err.h"

#ifdef __cplusplus
extern "C" {
#endif

esp_err_t sensors_init(void);
uint32_t sensors_battery_mv(void);

#ifdef __cplusplus
}
#endif
