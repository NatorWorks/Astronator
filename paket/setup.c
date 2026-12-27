// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

/* Windows-Setup und Deinstallation fuer Astronator.
   Installiert nur fuer den angemeldeten Benutzer, deshalb ohne Administratorrechte.
   Schalter: /S = ohne Fenster, /D=Ordner = Zielordner (als letzter Schalter) */
#define UNICODE
#define _UNICODE
#define COBJMACROS
#define _WIN32_WINNT 0x0A00
#include <initguid.h>
#include <windows.h>
#include <commctrl.h>
#include <knownfolders.h>
#include <objbase.h>
#include <shellapi.h>
#include <shlobj.h>
#include <shobjidl.h>
#include <stdio.h>
#include <wchar.h>

#define APP L"Astronator"
#define EXE L"Astronator.exe"
#define UNI L"Deinstallieren.exe"
#define UKEY L"Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\Astronator"
#define VERS L"1.0.1"
#define N 1024

static BOOL silent;
static int err(HWND w, const wchar_t *t) { if (!silent) MessageBoxW(w, t, APP, MB_ICONERROR | MB_OK); return 0; }

static BOOL known(REFKNOWNFOLDERID id, wchar_t *out) {
  PWSTR p = NULL;
  HRESULT h = SHGetKnownFolderPath(id, KF_FLAG_CREATE, NULL, &p);
  BOOL ok = SUCCEEDED(h) && wcslen(p) < N - 80;
  if (ok) wcscpy(out, p);
  CoTaskMemFree(p);
  return ok;
}
static void join(wchar_t *o, const wchar_t *d, const wchar_t *f) {
  size_t n = wcslen(d);
  _snwprintf(o, N, L"%ls%ls%ls", d, n && d[n - 1] == L'\\' ? L"" : L"\\", f);
  o[N - 1] = 0;
}
static LONG regs(const wchar_t *key, const wchar_t *name, const wchar_t *val) {
  return RegSetKeyValueW(HKEY_CURRENT_USER, key, name, REG_SZ, val, (DWORD)((wcslen(val) + 1) * sizeof(wchar_t)));
}
static void lnkpaths(wchar_t *start, wchar_t *desk) {
  wchar_t d[N];
  start[0] = desk[0] = 0;
  if (known(&FOLDERID_Programs, d)) join(start, d, APP L".lnk");
  if (known(&FOLDERID_Desktop, d)) join(desk, d, APP L".lnk");
}

#ifndef DEINST
static BOOL link(const wchar_t *lnk, const wchar_t *exe, const wchar_t *dir) {
  IShellLinkW *s = NULL;
  IPersistFile *f = NULL;
  BOOL ok = FALSE;
  if (FAILED(CoCreateInstance(&CLSID_ShellLink, NULL, CLSCTX_INPROC_SERVER, &IID_IShellLinkW, (void **)&s))) return FALSE;
  IShellLinkW_SetPath(s, exe);
  IShellLinkW_SetWorkingDirectory(s, dir);
  IShellLinkW_SetDescription(s, L"Astroaufnahmen stapeln und bearbeiten");
  IShellLinkW_SetIconLocation(s, exe, 0);
  if (SUCCEEDED(IShellLinkW_QueryInterface(s, &IID_IPersistFile, (void **)&f))) {
    ok = SUCCEEDED(IPersistFile_Save(f, lnk, TRUE));
    IPersistFile_Release(f);
  }
  IShellLinkW_Release(s);
  return ok;
}

/* schreibt eine eingebettete Datei zuerst daneben und tauscht sie dann aus */
static DWORD put(int id, const wchar_t *dir, const wchar_t *name) {
  wchar_t p[N], t[N];
  DWORD n = 0, e = 0;
  HRSRC r = FindResourceW(NULL, MAKEINTRESOURCEW(id), MAKEINTRESOURCEW(10));
  HGLOBAL g = r ? LoadResource(NULL, r) : NULL;
  void *d = g ? LockResource(g) : NULL;
  if (!d) return ERROR_RESOURCE_DATA_NOT_FOUND;
  DWORD sz = SizeofResource(NULL, r);
  join(p, dir, name);
  _snwprintf(t, N, L"%ls.neu", p);
  t[N - 1] = 0;
  HANDLE h = CreateFileW(t, GENERIC_WRITE, 0, NULL, CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, NULL);
  if (h == INVALID_HANDLE_VALUE) return GetLastError();
  if (!WriteFile(h, d, sz, &n, NULL) || n != sz) e = GetLastError() ? GetLastError() : ERROR_WRITE_FAULT;
  CloseHandle(h);
  if (!e && !MoveFileExW(t, p, MOVEFILE_REPLACE_EXISTING)) e = GetLastError();
  if (e) DeleteFileW(t);
  return e;
}

static BOOL install(HWND w, const wchar_t *dir, BOOL desk) {
  wchar_t exe[N], uni[N], q[N + 8], l1[N], l2[N], m[N + 400];
  size_t n = wcslen(dir);
  if (n < 4 || n > 240 || dir[1] != L':' || dir[2] != L'\\') return err(w, L"Bitte einen vollständigen Ordner angeben, zum Beispiel C:\\Programme\\Astronator.");
  int e = SHCreateDirectoryExW(NULL, dir, NULL);
  if (e != ERROR_SUCCESS && e != ERROR_ALREADY_EXISTS && e != ERROR_FILE_EXISTS)
    return err(w, L"Der Ordner kann nicht angelegt werden. Wähle einen Ordner, in den du schreiben darfst.");
  static const struct { int id; const wchar_t *n; } F[] = {{101, EXE}, {102, UNI}, {103, L"LIESMICH.txt"}, {104, L"LIZENZEN.txt"}, {105, L"AENDERUNGEN.txt"}, {106, L"LICENSE.txt"}};
  for (int i = 0; i < 6; i++) {
    DWORD c = put(F[i].id, dir, F[i].n);
    if (c) {
      if (i == 0 && (c == ERROR_SHARING_VIOLATION || c == ERROR_ACCESS_DENIED || c == ERROR_USER_MAPPED_FILE))
        return err(w, L"Die Programmdatei kann nicht ersetzt werden. Falls Astronator noch läuft, beende es und versuche es noch einmal. Sonst wähle einen Ordner, in den du schreiben darfst.");
      _snwprintf(m, N, L"%ls konnte nicht geschrieben werden (Fehler %lu). Ist die Festplatte voll?", F[i].n, c);
      return err(w, m);
    }
  }
  join(exe, dir, EXE);
  join(uni, dir, UNI);
  lnkpaths(l1, l2);
  if (!l1[0] || !link(l1, exe, dir)) err(w, L"Der Eintrag im Startmenü konnte nicht angelegt werden. Das Programm ist trotzdem installiert.");
  if (desk && l2[0]) link(l2, exe, dir);
  regs(UKEY, L"DisplayName", APP);
  regs(UKEY, L"DisplayVersion", VERS);
  regs(UKEY, L"Publisher", L"Sascha Pape");
  regs(UKEY, L"InstallLocation", dir);
  regs(UKEY, L"DisplayIcon", exe);
  _snwprintf(q, N, L"\"%ls\"", uni);
  regs(UKEY, L"UninstallString", q);
  _snwprintf(q, N, L"\"%ls\" /S", uni);
  regs(UKEY, L"QuietUninstallString", q);
  DWORD one = 1, kb = SizeofResource(NULL, FindResourceW(NULL, MAKEINTRESOURCEW(101), MAKEINTRESOURCEW(10))) / 1024 + 200;
  RegSetKeyValueW(HKEY_CURRENT_USER, UKEY, L"NoModify", REG_DWORD, &one, 4);
  RegSetKeyValueW(HKEY_CURRENT_USER, UKEY, L"NoRepair", REG_DWORD, &one, 4);
  RegSetKeyValueW(HKEY_CURRENT_USER, UKEY, L"EstimatedSize", REG_DWORD, &kb, 4);
  /* Projektdateien per Doppelklick oeffnen */
  regs(L"Software\\Classes\\.astronator", NULL, L"Astronator.Projekt");
  regs(L"Software\\Classes\\.fapp", NULL, L"Astronator.Projekt");
  regs(L"Software\\Classes\\Astronator.Projekt", NULL, L"Astronator-Projekt");
  _snwprintf(q, N, L"\"%ls\",0", exe);
  regs(L"Software\\Classes\\Astronator.Projekt\\DefaultIcon", NULL, q);
  _snwprintf(q, N, L"\"%ls\" \"%%1\"", exe);
  regs(L"Software\\Classes\\Astronator.Projekt\\shell\\open\\command", NULL, q);
  SHChangeNotify(SHCNE_ASSOCCHANGED, SHCNF_IDLIST, NULL, NULL);
  return TRUE;
}

static HWND eDir, cDesk, cRun, bOk;
static HFONT font, big;
static int dpi = 96;
#define S(x) MulDiv(x, dpi, 96)

static HWND ctl(HWND w, const wchar_t *cls, const wchar_t *t, DWORD st, int x, int y, int cx, int cy, int id, HFONT f) {
  HWND h = CreateWindowExW(!wcscmp(cls, L"EDIT") ? WS_EX_CLIENTEDGE : 0, cls, t, WS_CHILD | WS_VISIBLE | st, S(x), S(y), S(cx), S(cy), w, (HMENU)(INT_PTR)id, GetModuleHandleW(NULL), NULL);
  SendMessageW(h, WM_SETFONT, (WPARAM)f, TRUE);
  return h;
}
static void browse(HWND w) {
  wchar_t p[N], o[N];
  BROWSEINFOW b = {0};
  b.hwndOwner = w;
  b.lpszTitle = L"In welchen Ordner soll das Programm installiert werden?";
  b.ulFlags = BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE;
  PIDLIST_ABSOLUTE i = SHBrowseForFolderW(&b);
  if (!i) return;
  if (SHGetPathFromIDListW(i, p)) {
    size_t n = wcslen(p), k = wcslen(APP);
    if (n >= k && !_wcsicmp(p + n - k, APP)) wcscpy(o, p); else join(o, p, APP);
    SetWindowTextW(eDir, o);
  }
  CoTaskMemFree(i);
}
static LRESULT CALLBACK proc(HWND w, UINT m, WPARAM a, LPARAM l) {
  switch (m) {
  case WM_COMMAND:
    if (LOWORD(a) == 10) browse(w);
    else if (LOWORD(a) == IDCANCEL) DestroyWindow(w);
    else if (LOWORD(a) == IDOK) {
      wchar_t d[N], exe[N];
      GetWindowTextW(eDir, d, N);
      size_t n = wcslen(d);
      while (n > 3 && (d[n - 1] == L'\\' || d[n - 1] == L' ')) d[--n] = 0;
      EnableWindow(bOk, FALSE);
      SetCursor(LoadCursorW(NULL, (LPCWSTR)IDC_WAIT));
      BOOL ok = install(w, d, SendMessageW(cDesk, BM_GETCHECK, 0, 0) == BST_CHECKED);
      SetCursor(LoadCursorW(NULL, (LPCWSTR)IDC_ARROW));
      EnableWindow(bOk, TRUE);
      if (!ok) return 0;
      join(exe, d, EXE);
      if (SendMessageW(cRun, BM_GETCHECK, 0, 0) == BST_CHECKED) ShellExecuteW(w, L"open", exe, NULL, d, SW_SHOWNORMAL);
      else MessageBoxW(w, L"Astronator ist installiert. Du findest das Programm im Startmenü.", APP, MB_ICONINFORMATION);
      DestroyWindow(w);
    }
    return 0;
  case WM_CTLCOLORSTATIC:
    SetBkMode((HDC)a, TRANSPARENT);
    return (LRESULT)GetSysColorBrush(COLOR_WINDOW);
  case WM_DESTROY:
    PostQuitMessage(0);
    return 0;
  }
  return DefWindowProcW(w, m, a, l);
}

static void defdir(wchar_t *o) {
  DWORD n = N * sizeof(wchar_t) - 200;
  o[0] = 0;
  if (RegGetValueW(HKEY_CURRENT_USER, UKEY, L"InstallLocation", RRF_RT_REG_SZ, NULL, o, &n) == ERROR_SUCCESS && o[0]) return;
  wchar_t d[N];
  if (known(&FOLDERID_UserProgramFiles, d)) join(o, d, APP);
  else if (known(&FOLDERID_LocalAppData, d)) join(o, d, L"Programs\\" APP);
}

int WINAPI WinMain(HINSTANCE hi, HINSTANCE hp, LPSTR cl, int show) {
  wchar_t dir[N];
  CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
  defdir(dir);
  const wchar_t *c = GetCommandLineW(), *dd = wcsstr(c, L"/D=");
  if (wcsstr(c, L" /S")) silent = TRUE;
  if (dd && wcslen(dd + 3) < 240) wcscpy(dir, dd + 3);
  if (silent) return install(NULL, dir, TRUE) ? 0 : 1;
  INITCOMMONCONTROLSEX ic = {sizeof ic, ICC_STANDARD_CLASSES};
  InitCommonControlsEx(&ic);
  HDC dc = GetDC(NULL);
  dpi = GetDeviceCaps(dc, LOGPIXELSY);
  ReleaseDC(NULL, dc);
  NONCLIENTMETRICSW nm = {0};
  nm.cbSize = sizeof nm;
  SystemParametersInfoW(SPI_GETNONCLIENTMETRICS, sizeof nm, &nm, 0);
  font = CreateFontIndirectW(&nm.lfMessageFont);
  nm.lfMessageFont.lfHeight = -S(21);
  nm.lfMessageFont.lfWeight = FW_SEMIBOLD;
  big = CreateFontIndirectW(&nm.lfMessageFont);
  WNDCLASSW wc = {0};
  wc.lpfnWndProc = proc;
  wc.hInstance = hi;
  wc.hIcon = LoadIconW(hi, MAKEINTRESOURCEW(1));
  wc.hCursor = LoadCursorW(NULL, (LPCWSTR)IDC_ARROW);
  wc.hbrBackground = GetSysColorBrush(COLOR_WINDOW);
  wc.lpszClassName = L"AstronatorSetup";
  RegisterClassW(&wc);
  DWORD st = WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX;
  RECT r = {0, 0, S(520), S(306)};
  AdjustWindowRect(&r, st, FALSE);
  int W = r.right - r.left, H = r.bottom - r.top;
  HWND w = CreateWindowExW(0, L"AstronatorSetup", APP L" " VERS L" installieren", st, (GetSystemMetrics(SM_CXSCREEN) - W) / 2, (GetSystemMetrics(SM_CYSCREEN) - H) / 2, W, H, NULL, NULL, hi, NULL);
  if (!w) return 1;
  HWND ico = ctl(w, L"STATIC", L"", SS_ICON | SS_REALSIZECONTROL, 24, 22, 48, 48, 0, font);
  SendMessageW(ico, STM_SETICON, (WPARAM)LoadImageW(hi, MAKEINTRESOURCEW(1), IMAGE_ICON, S(48), S(48), 0), 0);
  ctl(w, L"STATIC", APP, 0, 88, 20, 410, 30, 0, big);
  ctl(w, L"STATIC", L"Astroaufnahmen stapeln und bearbeiten. Frei und ohne Lizenzschlüssel.", 0, 88, 52, 410, 22, 0, font);
  ctl(w, L"STATIC", L"&Zielordner", 0, 24, 98, 300, 20, 0, font);
  eDir = ctl(w, L"EDIT", dir, WS_TABSTOP | ES_AUTOHSCROLL, 24, 120, 362, 26, 11, font);
  ctl(w, L"BUTTON", L"&Durchsuchen", WS_TABSTOP, 394, 119, 102, 28, 10, font);
  cDesk = ctl(w, L"BUTTON", L"&Verknüpfung auf dem Desktop anlegen", WS_TABSTOP | BS_AUTOCHECKBOX, 24, 164, 460, 22, 12, font);
  cRun = ctl(w, L"BUTTON", L"&Programm nach der Installation starten", WS_TABSTOP | BS_AUTOCHECKBOX, 24, 190, 460, 22, 13, font);
  SendMessageW(cDesk, BM_SETCHECK, BST_CHECKED, 0);
  SendMessageW(cRun, BM_SETCHECK, BST_CHECKED, 0);
  bOk = ctl(w, L"BUTTON", L"&Installieren", WS_TABSTOP | BS_DEFPUSHBUTTON, 278, 254, 110, 30, IDOK, font);
  ctl(w, L"BUTTON", L"Abbrechen", WS_TABSTOP, 396, 254, 100, 30, IDCANCEL, font);
  ShowWindow(w, SW_SHOWNORMAL);
  SetFocus(bOk);
  MSG m;
  while (GetMessageW(&m, NULL, 0, 0) > 0)
    if (!IsDialogMessageW(w, &m)) {
      TranslateMessage(&m);
      DispatchMessageW(&m);
    }
  CoUninitialize();
  return 0;
}

#else /* ---------- Deinstallation ---------- */
/* Loescht nur den Zwischenspeicher des Programmfensters, Verknuepfungen auf andere Ordner werden nicht verfolgt */
static void leeren(const wchar_t *d) {
  wchar_t p[N];
  WIN32_FIND_DATAW f;
  join(p, d, L"*");
  HANDLE h = FindFirstFileW(p, &f);
  if (h != INVALID_HANDLE_VALUE) {
    do {
      if (!wcscmp(f.cFileName, L".") || !wcscmp(f.cFileName, L"..")) continue;
      join(p, d, f.cFileName);
      if (!(f.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY)) DeleteFileW(p);
      else if (f.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT) RemoveDirectoryW(p);
      else leeren(p);
    } while (FindNextFileW(h, &f));
    FindClose(h);
  }
  RemoveDirectoryW(d);
}
int WINAPI WinMain(HINSTANCE hi, HINSTANCE hp, LPSTR cl, int show) {
  wchar_t self[N], dir[N], p[N], tmp[N], l1[N], l2[N], own[N];
  CoInitializeEx(NULL, COINIT_APARTMENTTHREADED);
  if (wcsstr(GetCommandLineW(), L" /S")) silent = TRUE;
  if (!GetModuleFileNameW(NULL, self, N)) return 1;
  wcscpy(dir, self);
  wchar_t *b = wcsrchr(dir, L'\\');
  if (!b) return 1;
  *b = 0;
  if (!silent && MessageBoxW(NULL, L"Astronator von diesem Computer entfernen?\n\nDeine Bilder und Projekte bleiben erhalten.", APP, MB_ICONQUESTION | MB_YESNO) != IDYES) return 0;
  join(p, dir, EXE);
  if (!DeleteFileW(p) && GetLastError() != ERROR_FILE_NOT_FOUND) {
    err(NULL, L"Das Programm läuft noch. Beende es und versuche es noch einmal.");
    return 1;
  }
  join(p, dir, L"LIESMICH.txt"); DeleteFileW(p);
  join(p, dir, L"LIZENZEN.txt"); DeleteFileW(p);
  join(p, dir, L"AENDERUNGEN.txt"); DeleteFileW(p);
  join(p, dir, L"LICENSE.txt"); DeleteFileW(p);
  lnkpaths(l1, l2);
  if (l1[0]) DeleteFileW(l1);
  if (l2[0]) DeleteFileW(l2);
  if (known(&FOLDERID_LocalAppData, tmp)) {
    join(p, tmp, L"Astronator\\Fenster");
    leeren(p);
    join(own, tmp, L"Astronator");
    WIN32_FIND_DATAW w;
    join(p, own, L"sitzung-*"); /* Zwischendaten nach einem Absturz */
    HANDLE h = FindFirstFileW(p, &w);
    if (h != INVALID_HANDLE_VALUE) {
      do {
        join(p, own, w.cFileName);
        if (w.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) leeren(p);
      } while (FindNextFileW(h, &w));
      FindClose(h);
    }
    RemoveDirectoryW(own);
  }
  RegDeleteTreeW(HKEY_CURRENT_USER, UKEY);
  RegDeleteKeyW(HKEY_CURRENT_USER, UKEY);
  RegDeleteTreeW(HKEY_CURRENT_USER, L"Software\\Classes\\Astronator.Projekt");
  RegDeleteKeyW(HKEY_CURRENT_USER, L"Software\\Classes\\Astronator.Projekt");
  static const wchar_t *E[] = {L"Software\\Classes\\.astronator", L"Software\\Classes\\.fapp"};
  for (int i = 0; i < 2; i++) {
    DWORD n = sizeof own - 2;
    if (RegGetValueW(HKEY_CURRENT_USER, E[i], NULL, RRF_RT_REG_SZ, NULL, own, &n) == ERROR_SUCCESS && !wcscmp(own, L"Astronator.Projekt"))
      RegDeleteKeyW(HKEY_CURRENT_USER, E[i]);
  }
  SHChangeNotify(SHCNE_ASSOCCHANGED, SHCNF_IDLIST, NULL, NULL);
  /* Eine laufende Datei laesst sich verschieben: so wird der Ordner leer. Es wird nur ein leerer Ordner entfernt. */
  if (GetTempPathW(N - 60, tmp)) {
    SetCurrentDirectoryW(tmp);
    _snwprintf(p, N, L"%lsastronator-deinst-%lu.tmp", tmp, GetTickCount());
    p[N - 1] = 0;
    if (MoveFileExW(self, p, 0)) RemoveDirectoryW(dir);
  }
  if (!silent) MessageBoxW(NULL, L"Astronator wurde entfernt.", APP, MB_ICONINFORMATION);
  return 0;
}
#endif
