// SPDX-License-Identifier: AGPL-3.0-or-later

#pragma once
#include "esp_err.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Best-effort: returns ESP_OK on success, never aborts the boot. */
esp_err_t display_init(void);
void display_show_status(const char *line1, const char *line2);

#ifdef __cplusplus
}
#endif
