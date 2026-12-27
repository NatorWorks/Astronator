// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

#include "libraw/libraw.h"
#include <string.h>
#include <stdlib.h>
#include "shim.h"
#ifdef _WIN32
#include <windows.h>
#endif
extern "C" int fapp_raw_open(const char *path, fapp_raw *o, int headerOnly) {
  memset(o, 0, sizeof *o);
  LibRaw *r = new LibRaw();
  int e;
#ifdef _WIN32
  wchar_t w[2048];
  MultiByteToWideChar(CP_UTF8, 0, path, -1, w, 2048);
  e = r->open_file(w);
#else
  e = r->open_file(path);
#endif
  if (e == 0 && !headerOnly) e = r->unpack();
  if (e != 0) { strncpy(o->err, libraw_strerror(e), sizeof(o->err) - 1); delete r; return e; }
  libraw_data_t &d = r->imgdata;
  o->w = d.sizes.width; o->h = d.sizes.height;
  o->iso = d.other.iso_speed; o->shutter = d.other.shutter; o->ts = (long long)d.other.timestamp;
  o->focal = d.other.focal_len; o->aperture = d.other.aperture;
  snprintf(o->camera, sizeof(o->camera), "%s %s", d.idata.make, d.idata.model);
  o->colors = d.idata.colors;
  o->filters = d.idata.filters;
  for (int y = 0; y < 2; y++) for (int x = 0; x < 2; x++) {
    int c = d.idata.filters ? r->COLOR(y, x) : 1;
    o->cfa[y * 2 + x] = c == 3 ? 1 : c;
  }
  for (int y = 0; y < 6; y++) for (int x = 0; x < 6; x++) {
    int c = d.idata.filters ? r->COLOR(y, x) : 1;
    o->cfa6[y * 6 + x] = c == 3 ? 1 : c;
  }
  for (int i = 0; i < 4; i++) o->wb[i] = d.color.cam_mul[i];
  if (headerOnly) { delete r; return 0; }
  int W = d.sizes.raw_width, tm = d.sizes.top_margin, lm = d.sizes.left_margin;
  size_t n = (size_t)o->w * o->h;
  o->white = d.color.maximum;
  if (d.rawdata.raw_image) {
    o->planes = 1;
    o->data = (float *)malloc(n * sizeof(float));
    if (!o->data) { delete r; return -1; }
    size_t pitch = d.sizes.raw_pitch / 2;
    if (!pitch) pitch = W;
    /* Schwarzwert je CFA-Farbe: gemeinsamer Anteil + Kanalanteil + Musteranteil */
    unsigned black = d.color.black; const unsigned *cb = d.color.cblack;
    for (int y = 0; y < o->h; y++) {
      const unsigned short *s = d.rawdata.raw_image + (size_t)(y + tm) * pitch + lm;
      float *t = o->data + (size_t)y * o->w;
      for (int x = 0; x < o->w; x++) {
        int c = d.idata.filters ? r->COLOR(y, x) : 0;
        unsigned b = black + cb[c & 3];
        if (cb[4] && cb[5]) b += cb[6 + (y % cb[4]) * cb[5] + x % cb[5]];
        t[x] = (float)s[x] - (float)b;
      }
    }
    o->black = black + cb[1];
    if (cb[4] && cb[5]) o->black += cb[6];
  } else if (d.rawdata.color3_image || d.rawdata.color4_image) {
    /* bereits farbig (sRAW, Foveon, lineares DNG) */
    int nc = d.rawdata.color3_image ? 3 : 4;
    const unsigned short *b0 = d.rawdata.color3_image ? &d.rawdata.color3_image[0][0] : &d.rawdata.color4_image[0][0];
    size_t pitch = d.sizes.raw_pitch / 2; if (!pitch) pitch = (size_t)W * nc;
    o->planes = 3; o->filters = 0;
    o->data = (float *)malloc(3 * n * sizeof(float));
    if (!o->data) { delete r; return -1; }
    for (int c = 0; c < 3; c++) for (int y = 0; y < o->h; y++) {
      const unsigned short *s = b0 + (size_t)(y + tm) * pitch + (size_t)lm * nc + c;
      float *t = o->data + c * n + (size_t)y * o->w;
      float b = (float)(d.color.black + d.color.cblack[c]);
      for (int x = 0; x < o->w; x++) t[x] = (float)s[(size_t)x * nc] - b;
    }
    o->black = d.color.black;
  } else { strcpy(o->err, "RAW-Unterformat wird nicht unterstuetzt"); delete r; return -2; }
  delete r;
  return 0;
}
extern "C" void fapp_raw_free(fapp_raw *o) { free(o->data); o->data = 0; }
