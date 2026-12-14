// SPDX-License-Identifier: AGPL-3.0-or-later

#pragma once

#ifdef __cplusplus
extern "C" {
#endif

/* Best-effort: returns 0 on success. Never blocks the boot. */
int display_init(void);
void display_show_status(const char *line1, const char *line2);

#ifdef __cplusplus
}
#endif
