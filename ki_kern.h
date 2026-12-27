// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

// wird je Befehlssatz einmal eingebunden: NAME, ATTR
ATTR static void NAME(const float *restrict in, int stride, int k, int ci, const float *restrict w, const float *restrict bias, float *restrict out, int ostride, int n) {
#pragma clang fp contract(fast)
  // n Bildpunkte (1..6), 16 Ausgabekanaele; k = 1 oder 3
  v8 a[6], b[6];
  v8 ba = LD(bias), bb = LD(bias + 8);
  for (int i = 0; i < n; i++) { a[i] = ba; b[i] = bb; }
  if (n == 6) {
    v8 a0 = ba, a1 = ba, a2 = ba, a3 = ba, a4 = ba, a5 = ba, b0 = bb, b1 = bb, b2 = bb, b3 = bb, b4 = bb, b5 = bb;
    for (int y = 0; y < k; y++) {
      const float *p = in + (size_t)y * stride;
      for (int c = 0; c < k * ci; c++, w += 16) {
        v8 w0 = LD(w), w1 = LD(w + 8), t;
        t = B8(p[c]); a0 += t * w0; b0 += t * w1;
        t = B8(p[c + ci]); a1 += t * w0; b1 += t * w1;
        t = B8(p[c + 2 * ci]); a2 += t * w0; b2 += t * w1;
        t = B8(p[c + 3 * ci]); a3 += t * w0; b3 += t * w1;
        t = B8(p[c + 4 * ci]); a4 += t * w0; b4 += t * w1;
        t = B8(p[c + 5 * ci]); a5 += t * w0; b5 += t * w1;
      }
    }
    a[0] = a0; a[1] = a1; a[2] = a2; a[3] = a3; a[4] = a4; a[5] = a5;
    b[0] = b0; b[1] = b1; b[2] = b2; b[3] = b3; b[4] = b4; b[5] = b5;
  } else {
    for (int y = 0; y < k; y++) {
      const float *p = in + (size_t)y * stride;
      for (int c = 0; c < k * ci; c++, w += 16) {
        v8 w0 = LD(w), w1 = LD(w + 8);
        for (int i = 0; i < n; i++) { v8 t = B8(p[c + i * ci]); a[i] += t * w0; b[i] += t * w1; }
      }
    }
  }
  for (int i = 0; i < n; i++) { ST(out + (size_t)i * ostride, a[i]); ST(out + (size_t)i * ostride + 8, b[i]); }
}
