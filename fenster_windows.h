// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

#pragma once
#include <wchar.h>
int fenster_zeigen(const wchar_t *url, const wchar_t *daten); // 0 = geschlossen, 1 = Laufzeit fehlt, 2 = Fehler
void fenster_schliessen(void);
int fenster_fehlt(void);
void fenster_fehler(void);
