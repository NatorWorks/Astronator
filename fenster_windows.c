// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

// Programmfenster unter Windows. Nutzt die Systemkomponente WebView2 direkt, ohne Microsofts Lader-DLL.
// Es sind nur die Teile der COM-Schnittstellen beschrieben, die hier gebraucht werden.
#define UNICODE
#define _WIN32_WINNT 0x0A00
#include "fenster_windows.h"
#include <objbase.h>
#include <stdio.h>
#include <stdlib.h>
#include <wchar.h>
#include <windows.h>

typedef HRESULT(WINAPI *MK)(BOOLEAN, int, const wchar_t *, void *, void *);
typedef struct { void **v; } Obj;
#define M(o, i, ...) ((HRESULT(WINAPI *)(__VA_ARGS__))((Obj *)(o))->v[i])

static HWND hw;
static Obj *ctl, *web;
static int fehler;
static DWORD letzte;
static const wchar_t *ziel;

static void groesse(void) {
  if (!ctl) return;
  RECT r;
  GetClientRect(hw, &r);
  M(ctl, 6, void *, RECT)(ctl, r); // put_Bounds
}

// Rueckrufobjekte: leben so lange wie das Programm
// Jedes Objekt kennt nur IUnknown und seine eigene Schnittstelle
#define QI(name, a, b, c, d0, d1, d2, d3, d4, d5, d6, d7) \
  static HRESULT WINAPI name(void *t, REFIID i, void **o) { \
    static const GUID g = {a, b, c, {d0, d1, d2, d3, d4, d5, d6, d7}}; \
    static const GUID unk = {0, 0, 0, {0xC0, 0, 0, 0, 0, 0, 0, 0x46}}; \
    BOOL ja = !memcmp(i, &g, sizeof g) || !memcmp(i, &unk, sizeof unk); \
    *o = ja ? t : NULL; \
    return ja ? S_OK : E_NOINTERFACE; \
  }
QI(qiNeu, 0xd4c185fe, 0xc81c, 0x4989, 0x97, 0xaf, 0x2d, 0x3f, 0xa7, 0xab, 0x56, 0x51)
QI(qiAb, 0x79e0aea4, 0x990b, 0x42d9, 0xaa, 0x1d, 0x0f, 0xcc, 0x2e, 0x5b, 0xc7, 0xf1)
QI(qiCtl, 0x6c4819f3, 0xc9b7, 0x4260, 0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c)
QI(qiEnv, 0x4e8a3389, 0xc9d8, 0x4bd2, 0xb6, 0xb5, 0x12, 0x4f, 0xee, 0x6c, 0xc1, 0x4d)
QI(qiJs, 0x49511172, 0xcc67, 0x4bca, 0x99, 0x23, 0x13, 0x71, 0x12, 0xf4, 0xc4, 0xcc)
QI(qiNach, 0x57213f19, 0x00e6, 0x49fa, 0x8e, 0x07, 0x89, 0x8e, 0xa0, 0x1e, 0xcb, 0xd2)
static ULONG WINAPI ref(void *t) { return 1; }

static HRESULT WINAPI neuesFenster(void *t, void *s, void *args) {
  M(args, 6, void *, BOOL)(args, TRUE); // put_Handled: keine weiteren Fenster
  return S_OK;
}
static void *vNeu[] = {qiNeu, ref, ref, neuesFenster};
static Obj oNeu = {vNeu};

static HRESULT WINAPI abgestuerzt(void *t, void *s, void *args) {
  M(web, 5, void *, const wchar_t *)(web, ziel);
  return S_OK;
}
static void *vAb[] = {qiAb, ref, ref, abgestuerzt};
static Obj oAb = {vAb};

// Beim Ablegen schickt die Oberflaeche die Datei- und Ordnerobjekte her; nur das Programm darf deren Pfade lesen
static HRESULT WINAPI nachricht(void *t, void *s, void *args) {
  static const GUID gArgs2 = {0x06fc7ab7, 0xc90c, 0x4297, {0x93, 0x89, 0x33, 0xca, 0x01, 0xcf, 0x6d, 0x5e}};
  static const GUID gDatei = {0xf2c19559, 0x6bc1, 0x4583, {0xa7, 0x57, 0x90, 0x02, 0x1b, 0xe9, 0xaf, 0xec}};
  static const GUID gGriff = {0xc65100ac, 0x0de2, 0x5551, {0xa3, 0x62, 0x23, 0xd9, 0xbd, 0x1d, 0x0e, 0x1f}};
  Obj *a2 = NULL, *l = NULL;
  UINT32 n = 0;
  if (FAILED(M(args, 0, void *, REFIID, void **)(args, &gArgs2, (void **)&a2)) || !a2) return S_OK;
  if (SUCCEEDED(M(a2, 6, void *, void **)(a2, (void **)&l)) && l) {
    M(l, 3, void *, UINT32 *)(l, &n);
    size_t cap = 64 + (size_t)n * 6 * 1100, k = 0;
    wchar_t *b = n && n <= 20000 ? malloc(cap * sizeof *b) : NULL;
    if (b) {
      k = (size_t)swprintf(b, cap, L"window.ablage&&ablage([");
      int da = 0;
      for (UINT32 i = 0; i < n; i++) {
        Obj *o = NULL, *f = NULL;
        LPWSTR p = NULL;
        if (FAILED(M(l, 4, void *, UINT32, void **)(l, i, (void **)&o)) || !o) continue;
        if (SUCCEEDED(M(o, 0, void *, REFIID, void **)(o, &gDatei, (void **)&f)) && f) M(f, 3, void *, LPWSTR *)(f, &p);
        else if (SUCCEEDED(M(o, 0, void *, REFIID, void **)(o, &gGriff, (void **)&f)) && f) M(f, 4, void *, LPWSTR *)(f, &p);
        if (f) M(f, 2, void *)(f);
        M(o, 2, void *)(o);
        if (!p) continue;
        if (*p && k + wcslen(p) * 6 + 16 < cap) {
          if (da++) b[k++] = L',';
          b[k++] = L'"';
          for (const wchar_t *c = p; *c; c++) {
            if (*c == L'"' || *c == L'\\' || *c < 32 || *c == 0x2028 || *c == 0x2029) k += (size_t)swprintf(b + k, 8, L"\\u%04x", *c);
            else b[k++] = *c;
          }
          b[k++] = L'"';
        }
        CoTaskMemFree(p);
      }
      wcscpy(b + k, L"])");
      M(web, 29, void *, const wchar_t *, void *)(web, b, NULL);
      free(b);
    }
    M(l, 2, void *)(l);
  }
  M(a2, 2, void *)(a2);
  return S_OK;
}
static void *vNach[] = {qiNach, ref, ref, nachricht};
static Obj oNach = {vNach};

static HRESULT WINAPI ctlDa(void *t, HRESULT hr, void *c) {
  if (FAILED(hr) || !c) {
    fehler = 2;
    PostMessageW(hw, WM_APP, 0, 0);
    return S_OK;
  }
  ctl = c;
  M(ctl, 1, void *)(ctl); // AddRef
  M(ctl, 25, void *, void **)(ctl, (void **)&web);
  Obj *set = NULL;
  M(web, 3, void *, void **)(web, (void **)&set);
  if (set) {
    M(set, 10, void *, BOOL)(set, FALSE); // Statusleiste
    M(set, 12, void *, BOOL)(set, FALSE); // Entwicklerwerkzeuge
    M(set, 2, void *)(set);
  }
  INT64 tok;
  M(web, 44, void *, void *, INT64 *)(web, &oNeu, &tok);
  M(web, 25, void *, void *, INT64 *)(web, &oAb, &tok);
  M(web, 34, void *, void *, INT64 *)(web, &oNach, &tok);
  groesse();
  M(web, 5, void *, const wchar_t *)(web, ziel); // Navigate
  M(ctl, 12, void *, int)(ctl, 0);               // MoveFocus
  return S_OK;
}
static void *vCtl[] = {qiCtl, ref, ref, ctlDa};
static Obj oCtl = {vCtl};

static HRESULT WINAPI envDa(void *t, HRESULT hr, void *env) {
  if (FAILED(hr) || !env || FAILED(M(env, 3, void *, HWND, void *)(env, hw, &oCtl))) {
    fehler = 2;
    PostMessageW(hw, WM_APP, 0, 0);
  }
  return S_OK;
}
static void *vEnv[] = {qiEnv, ref, ref, envDa};
static Obj oEnv = {vEnv};

static HRESULT WINAPI antwort(void *t, HRESULT hr, const wchar_t *erg) {
  letzte = 0;
  if (FAILED(hr) || !erg || wcscmp(erg, L"1")) PostMessageW(hw, WM_APP, 0, 0); // Oberflaeche nicht geladen
  return S_OK;
}
static void *vJs[] = {qiJs, ref, ref, antwort};
static Obj oJs = {vJs};

static LRESULT CALLBACK proc(HWND w, UINT m, WPARAM a, LPARAM l) {
  switch (m) {
  case WM_SIZE:
    groesse();
    return 0;
  case WM_DPICHANGED: { // Wechsel auf einen Bildschirm mit anderer Skalierung
    RECT *r = (RECT *)l;
    SetWindowPos(w, NULL, r->left, r->top, r->right - r->left, r->bottom - r->top, SWP_NOZORDER | SWP_NOACTIVATE);
    return 0;
  }
  case WM_MOVE:
    if (ctl) M(ctl, 23, void *)(ctl);
    return 0;
  case WM_SETFOCUS:
    if (ctl) M(ctl, 12, void *, int)(ctl, 0);
    return 0;
  case WM_GETMINMAXINFO:
    ((MINMAXINFO *)l)->ptMinTrackSize.x = 880;
    ((MINMAXINFO *)l)->ptMinTrackSize.y = 580;
    return 0;
  case WM_CLOSE: {
    // erst die Oberflaeche fragen; antwortet sie nicht, schliesst der naechste Klick auf jeden Fall
    DWORD t = GetTickCount();
    if (web && letzte && t - letzte < 1500) return 0;
    if (web && !letzte) {
      letzte = t ? t : 1;
      if (SUCCEEDED(M(web, 29, void *, const wchar_t *, void *)(web, L"window.fensterZu?(fensterZu(),1):0", &oJs))) return 0;
    }
    DestroyWindow(w);
    return 0;
  }
  case WM_APP:
    DestroyWindow(w);
    return 0;
  case WM_DESTROY:
    if (ctl) M(ctl, 24, void *)(ctl); // Close
    ctl = web = NULL;
    PostQuitMessage(0);
    return 0;
  }
  return DefWindowProcW(w, m, a, l);
}

// sucht die installierte WebView2-Laufzeit
static BOOL laufzeit(wchar_t *dll, DWORD n) {
  static const wchar_t *K = L"SOFTWARE\\Microsoft\\EdgeUpdate\\ClientState\\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}";
  const HKEY R[] = {HKEY_LOCAL_MACHINE, HKEY_CURRENT_USER};
  for (int i = 0; i < 2; i++) {
    HKEY k;
    if (RegOpenKeyExW(R[i], K, 0, KEY_READ | KEY_WOW64_32KEY, &k)) continue;
    wchar_t d[600];
    DWORD z = sizeof d - 2;
    LONG e = RegGetValueW(k, NULL, L"EBWebView", RRF_RT_REG_SZ, NULL, d, &z);
    RegCloseKey(k);
    if (e) continue;
    _snwprintf(dll, n, L"%ls\\EBWebView\\x64\\EmbeddedBrowserWebView.dll", d);
    dll[n - 1] = 0;
    if (GetFileAttributesW(dll) != INVALID_FILE_ATTRIBUTES) return TRUE;
  }
  return FALSE;
}

void fenster_schliessen(void) {
  if (hw) PostMessageW(hw, WM_APP, 0, 0);
}
int fenster_fehlt(void) {
  return MessageBoxW(NULL, L"Für das Programmfenster fehlt die Windows-Komponente „WebView2“. Sie ist bei Windows 11 dabei und bei Windows 10 meistens auch.\n\nJetzt die Downloadseite von Microsoft öffnen? Starte Astronator danach neu.", L"Astronator", MB_ICONINFORMATION | MB_YESNO) == IDYES;
}

void fenster_fehler(void) {
  MessageBoxW(NULL, L"Das Programmfenster konnte nicht geöffnet werden. Meist hilft es, „Microsoft Edge WebView2 Runtime“ unter Windows-Einstellungen, Apps zu reparieren und Astronator neu zu starten.", L"Astronator", MB_ICONERROR);
}

int fenster_zeigen(const wchar_t *url, const wchar_t *daten) {
  wchar_t dll[800];
  if (!laufzeit(dll, 800)) return 1;
  HMODULE h = LoadLibraryExW(dll, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
  MK mk = h ? (MK)(void *)GetProcAddress(h, "CreateWebViewEnvironmentWithOptionsInternal") : NULL;
  if (!mk) return 2;
  ziel = url;
  CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
  HINSTANCE hi = GetModuleHandleW(NULL);
  WNDCLASSW wc = {0};
  wc.lpfnWndProc = proc;
  wc.hInstance = hi;
  wc.hIcon = LoadIconW(hi, MAKEINTRESOURCEW(1));
  wc.hCursor = LoadCursorW(NULL, (LPCWSTR)IDC_ARROW);
  wc.hbrBackground = CreateSolidBrush(RGB(16, 18, 21));
  wc.lpszClassName = L"Astronator";
  RegisterClassW(&wc);
  RECT a;
  SystemParametersInfoW(SPI_GETWORKAREA, 0, &a, 0);
  int aw = a.right - a.left, ah = a.bottom - a.top, dpi;
  HDC dc = GetDC(NULL);
  dpi = GetDeviceCaps(dc, LOGPIXELSY);
  ReleaseDC(NULL, dc);
  int w = MulDiv(1400, dpi, 96), hh = MulDiv(900, dpi, 96);
  BOOL gross = w > aw || hh > ah;
  if (w > aw) w = aw;
  if (hh > ah) hh = ah;
  hw = CreateWindowExW(0, L"Astronator", L"Astronator", WS_OVERLAPPEDWINDOW | WS_CLIPCHILDREN, a.left + (aw - w) / 2, a.top + (ah - hh) / 2, w, hh, NULL, NULL, hi, NULL);
  if (!hw) return 2;
  HMODULE dwm = LoadLibraryW(L"dwmapi.dll"); // dunkle Titelleiste, wo verfuegbar
  if (dwm) {
    HRESULT(WINAPI * f)(HWND, DWORD, const void *, DWORD) = (void *)GetProcAddress(dwm, "DwmSetWindowAttribute");
    BOOL an = TRUE;
    if (f) f(hw, 20, &an, sizeof an);
  }
  ShowWindow(hw, gross ? SW_SHOWMAXIMIZED : SW_SHOWNORMAL);
  if (FAILED(mk(TRUE, 0, daten, NULL, &oEnv))) {
    fehler = 2;
    DestroyWindow(hw);
  }
  MSG m;
  while (GetMessageW(&m, NULL, 0, 0) > 0) {
    TranslateMessage(&m);
    DispatchMessageW(&m);
  }
  hw = NULL;
  return fehler;
}
