// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

#pragma once
#include <stddef.h>
typedef struct ki_netz ki_netz;
ki_netz *ki_laden(const void *daten, size_t n); // Gewichte als float16, NULL bei Fehler
int ki_rechnen(const ki_netz *k, const float *ein, float *aus, int H, int W); // 3 Ebenen, H und W durch 16 teilbar
int ki_schnell(void);
