// SPDX-License-Identifier: AGPL-3.0-or-later

#pragma once
#include <stdbool.h>
#include <stdint.h>
#include "esp_err.h"

#ifdef __cplusplus
extern "C" {
#endif

esp_err_t wifi_sta_init(void);
/* Wait up to timeout_ms for a station IP. Returns true if connected. */
bool wifi_sta_wait_connected(uint32_t timeout_ms);

#ifdef __cplusplus
}
#endif
