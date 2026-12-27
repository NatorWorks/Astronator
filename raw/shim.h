// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

#pragma once
#ifdef __cplusplus
extern "C" {
#endif
typedef struct {
  int w, h, planes, colors; unsigned filters; int cfa[4]; int cfa6[36];
  float white, black, iso, shutter, focal, aperture; float wb[4]; long long ts;
  char camera[160]; char err[200]; float *data;
} fapp_raw;
int fapp_raw_open(const char *path, fapp_raw *o, int headerOnly);
void fapp_raw_free(fapp_raw *o);
#ifdef __cplusplus
}
#endif
