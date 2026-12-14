// SPDX-License-Identifier: AGPL-3.0-or-later

#pragma once
#include "esp_err.h"

#ifdef __cplusplus
extern "C" {
#endif

esp_err_t wifi_sta_init(void);
void wifi_sta_wait_connected(void);

#ifdef __cplusplus
}
#endif
