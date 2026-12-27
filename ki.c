// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

// Eigene kleine Rechenmaschine fuer das Astronator-Netz (U-Netz mit Restbloecken), ohne Fremdbibliothek
#include "ki.h"
#include <cpuid.h>
#include <math.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
typedef float v8 __attribute__((vector_size(32)));
typedef float v8u __attribute__((vector_size(32), aligned(4)));
#define LD(p) ((v8) * (const v8u *)(p))
#define ST(p, v) (*(v8u *)(p) = (v))
#define B8(x) ((v8){(x), (x), (x), (x), (x), (x), (x), (x)})
#define ATTR
#define NAME kern_einfach
#include "ki_kern.h"
#undef ATTR
#undef NAME
#define ATTR __attribute__((target("avx2,fma")))
#define NAME kern_avx2
#include "ki_kern.h"
typedef void (*kernfn)(const float *restrict, int, int, int, const float *restrict, const float *restrict, float *restrict, int, int);

typedef struct { int ci, co, k; float *w, *b; } lage;
#define NL 24
struct ki_netz { lage l[NL]; kernfn f; };
enum { EIN, E1A, E1B, D1, E2A, E2B, D2, E3A, E3B, D3, M1A, M1B, M2A, M2B, U3, F3A, F3B, U2, F2A, F2B, U1, F1A, F1B, AUS };
static const short FORM[NL][3] = {{12, 32, 3}, {32, 32, 3}, {32, 32, 3}, {128, 64, 1}, {64, 64, 3}, {64, 64, 3}, {256, 96, 1}, {96, 96, 3}, {96, 96, 3}, {384, 128, 1}, {128, 128, 3}, {128, 128, 3}, {128, 128, 3}, {128, 128, 3}, {128, 384, 1}, {96, 96, 3}, {96, 96, 3}, {96, 256, 1}, {64, 64, 3}, {64, 64, 3}, {64, 128, 1}, {32, 32, 3}, {32, 32, 3}, {32, 12, 3}};

static float halb(uint16_t h) {
  uint32_t s = (uint32_t)(h & 0x8000) << 16, e = (h >> 10) & 31, m = h & 1023;
  union { uint32_t u; float f; } v;
  if (e == 0) { v.f = ldexpf((float)m, -24); v.u |= s; return v.f; }
  v.u = s | ((e + 112) << 23) | (m << 13);
  return v.f;
}
int ki_schnell(void) {
  // selbst abfragen: Prozessor UND Betriebssystem muessen die breiten Register unterstuetzen
  unsigned a, b, c, d, lo, hi;
  if (!__get_cpuid(1, &a, &b, &c, &d)) return 0;
  if (!(c & (1u << 12)) || !(c & (1u << 27)) || !(c & (1u << 28))) return 0; // FMA, OSXSAVE, AVX
  __asm__ volatile("xgetbv" : "=a"(lo), "=d"(hi) : "c"(0));
  if ((lo & 6) != 6) return 0;
  if (!__get_cpuid_count(7, 0, &a, &b, &c, &d)) return 0;
  return (b >> 5) & 1; // AVX2
}
ki_netz *ki_laden(const void *d, size_t n) {
  const uint16_t *q = d;
  size_t need = 0;
  for (int i = 0; i < NL; i++) need += (size_t)FORM[i][1] * (FORM[i][0] * FORM[i][2] * FORM[i][2] + 1);
  if (n != need * 2) return NULL;
  ki_netz *k = calloc(1, sizeof *k);
  if (!k) return NULL;
  k->f = ki_schnell() ? kern_avx2 : kern_einfach;
  for (int i = 0; i < NL; i++) {
    lage *l = &k->l[i];
    l->ci = FORM[i][0]; l->co = FORM[i][1]; l->k = FORM[i][2];
    int K = l->k, bl = (l->co + 15) / 16;
    l->w = calloc((size_t)bl * 16 * K * K * l->ci, 4);
    l->b = calloc((size_t)bl * 16, 4);
    if (!l->w || !l->b) return NULL;
    for (int o = 0; o < l->co; o++) for (int c = 0; c < l->ci; c++) for (int y = 0; y < K; y++) for (int x = 0; x < K; x++)
      l->w[(size_t)(o / 16) * 16 * K * K * l->ci + ((size_t)(y * K + x) * l->ci + c) * 16 + o % 16] = halb(*q++);
    for (int o = 0; o < l->co; o++) l->b[o] = halb(*q++);
  }
  return k;
}
// Ausgabe hat auf 16 gerundete Kanalzahl; pad ist Arbeitsspeicher (H+2)*(W+2)*ci
static void falten(const ki_netz *k, int i, const float *in, float *out, int H, int W, float *pad) {
  const lage *l = &k->l[i];
  int ci = l->ci, K = l->k, bl = (l->co + 15) / 16, oc = bl * 16;
  const float *src = in;
  int st = W * ci;
  if (K == 3) {
    st = (W + 2) * ci;
    memset(pad, 0, (size_t)st * 4);
    memset(pad + (size_t)(H + 1) * st, 0, (size_t)st * 4);
    for (int y = 0; y < H; y++) {
      float *p = pad + (size_t)(y + 1) * st;
      memset(p, 0, (size_t)ci * 4);
      memcpy(p + ci, in + (size_t)y * W * ci, (size_t)W * ci * 4);
      memset(p + (size_t)(W + 1) * ci, 0, (size_t)ci * 4);
    }
    src = pad;
  }
  for (int y = 0; y < H; y++)
    for (int b = 0; b < bl; b++)
      for (int x = 0; x < W; x += 6)
        k->f(src + (size_t)y * st + (size_t)x * ci, st, K, ci, l->w + (size_t)b * 16 * K * K * ci, l->b + b * 16, out + ((size_t)y * W + x) * oc + b * 16, oc, W - x < 6 ? W - x : 6);
}
static void rest(const ki_netz *k, int i, float *x, int H, int W, float *t1, float *t2, float *pad) {
  size_t n = (size_t)H * W * k->l[i].co;
  falten(k, i, x, t1, H, W, pad);
  for (size_t j = 0; j < n; j++) t1[j] = t1[j] > 0 ? t1[j] : 0;
  falten(k, i + 1, t1, t2, H, W, pad);
  for (size_t j = 0; j < n; j++) x[j] += t2[j];
}
// c Kanaele -> 4c bei halber Groesse (Reihenfolge wie pixel_unshuffle) und zurueck
static void klein(const float *in, float *out, int H, int W, int c) {
  for (int y = 0; y < H / 2; y++) for (int x = 0; x < W / 2; x++) {
    float *o = out + ((size_t)y * (W / 2) + x) * 4 * c;
    for (int q = 0; q < 4; q++) {
      const float *p = in + ((size_t)(2 * y + q / 2) * W + 2 * x + q % 2) * c;
      for (int j = 0; j < c; j++) o[j * 4 + q] = p[j];
    }
  }
}
static void grossplus(const float *in, float *out, int H, int W, int c) { // addiert auf die Querverbindung
  for (int y = 0; y < H; y++) for (int x = 0; x < W; x++) {
    const float *p = in + ((size_t)y * W + x) * 4 * c;
    for (int q = 0; q < 4; q++) {
      float *o = out + ((size_t)(2 * y + q / 2) * 2 * W + 2 * x + q % 2) * c;
      for (int j = 0; j < c; j++) o[j] += p[j * 4 + q];
    }
  }
}
int ki_rechnen(const ki_netz *k, const float *ein, float *aus, int H, int W) {
  int h = H / 2, w = W / 2;
  size_t n = (size_t)h * w;
  size_t gp = (size_t)(h + 2) * (w + 2) * 32 + (size_t)(H + W + 64) * 64;
  float *m = malloc((n * 32 * 7 + gp + 4096) * 4);
  if (!m) return -1;
  float *x1 = m, *x2 = x1 + n * 32, *x3 = x2 + n * 16, *x4 = x3 + n * 6, *t1 = x4 + n * 2, *t2 = t1 + n * 32, *t3 = t2 + n * 32, *pad = t3 + n * 32;
  for (int y = 0; y < h; y++) for (int x = 0; x < w; x++) for (int c = 0; c < 3; c++) for (int q = 0; q < 4; q++)
    t1[((size_t)y * w + x) * 12 + c * 4 + q] = ein[(size_t)c * H * W + (size_t)(2 * y + q / 2) * W + 2 * x + q % 2];
  falten(k, EIN, t1, x1, h, w, pad);
  rest(k, E1A, x1, h, w, t1, t2, pad);
  klein(x1, t1, h, w, 32);
  falten(k, D1, t1, x2, h / 2, w / 2, pad);
  rest(k, E2A, x2, h / 2, w / 2, t1, t2, pad);
  klein(x2, t1, h / 2, w / 2, 64);
  falten(k, D2, t1, x3, h / 4, w / 4, pad);
  rest(k, E3A, x3, h / 4, w / 4, t1, t2, pad);
  klein(x3, t1, h / 4, w / 4, 96);
  falten(k, D3, t1, x4, h / 8, w / 8, pad);
  rest(k, M1A, x4, h / 8, w / 8, t1, t2, pad);
  rest(k, M2A, x4, h / 8, w / 8, t1, t2, pad);
  falten(k, U3, x4, t3, h / 8, w / 8, pad);
  grossplus(t3, x3, h / 8, w / 8, 96);
  rest(k, F3A, x3, h / 4, w / 4, t1, t2, pad);
  falten(k, U2, x3, t3, h / 4, w / 4, pad);
  grossplus(t3, x2, h / 4, w / 4, 64);
  rest(k, F2A, x2, h / 2, w / 2, t1, t2, pad);
  falten(k, U1, x2, t3, h / 2, w / 2, pad);
  grossplus(t3, x1, h / 2, w / 2, 32);
  rest(k, F1A, x1, h, w, t1, t2, pad);
  falten(k, AUS, x1, t1, h, w, pad);
  for (int y = 0; y < h; y++) for (int x = 0; x < w; x++) for (int c = 0; c < 3; c++) for (int q = 0; q < 4; q++) {
    size_t i = (size_t)c * H * W + (size_t)(2 * y + q / 2) * W + 2 * x + q % 2;
    aus[i] = ein[i] + t1[((size_t)y * w + x) * 16 + c * 4 + q];
  }
  free(m);
  return 0;
}
