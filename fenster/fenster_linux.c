// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

// Programmfenster unter Linux (X11 und Wayland). Nutzt die Systemkomponente WebKitGTK, die erst zur
// Laufzeit geladen wird, damit dieselbe Datei auf allen Distributionen läuft.
// Aufruf: astronator-fenster URL   Ende: 0 = geschlossen, 3 = Fenster nicht möglich
#include <dlfcn.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

typedef void *P;
static P gtk, wk;
static P win, view;
static time_t last;
static const char *start;

static P sym(P l, const char *n, int must) {
  P f = dlsym(l, n);
  if (!f && must) {
    fprintf(stderr, "Funktion %s fehlt\n", n);
    exit(3);
  }
  return f;
}
#define F(lib, ret, name, ...) ret (*name)(__VA_ARGS__) = (ret(*)(__VA_ARGS__))sym(lib, #name, 1)
#define O(lib, ret, name, ...) ret (*name)(__VA_ARGS__) = (ret(*)(__VA_ARGS__))sym(lib, #name, 0)

static void ende(void) {
  F(gtk, void, gtk_main_quit, void);
  gtk_main_quit();
}
// Schliessen fragt erst die Oberflaeche (laufende Berechnung, ungesichertes Bild).
// Antwortet sie nicht, schliesst der naechste Klick das Fenster auf jeden Fall.
static int neu; // 1 = neuere JavaScript-Schnittstelle
static void on_antwort(P o, P res, P d) {
  last = 0;
  P v = 0;
  F(wk, int, jsc_value_to_int32, P);
  if (neu) {
    F(wk, P, webkit_web_view_evaluate_javascript_finish, P, P, P);
    v = webkit_web_view_evaluate_javascript_finish(o, res, 0);
  } else {
    F(wk, P, webkit_web_view_run_javascript_finish, P, P, P);
    F(wk, P, webkit_javascript_result_get_js_value, P);
    P r = webkit_web_view_run_javascript_finish(o, res, 0);
    v = r ? webkit_javascript_result_get_js_value(r) : 0;
  }
  if (!v || !jsc_value_to_int32(v)) ende(); // Oberflaeche nicht geladen
}
static int on_close(P w, P e, P d) {
  time_t t = time(0);
  if (last && t - last > 1) {
    ende();
    return 1;
  }
  if (last) return 1;
  last = t;
  const char *s = "window.fensterZu?(fensterZu(),1):0";
  O(wk, void, webkit_web_view_evaluate_javascript, P, const char *, long, const char *, const char *, P, P, P);
  neu = webkit_web_view_evaluate_javascript != 0;
  if (neu) webkit_web_view_evaluate_javascript(view, s, -1, 0, 0, 0, (P)on_antwort, 0);
  else {
    F(wk, void, webkit_web_view_run_javascript, P, const char *, P, P, P);
    webkit_web_view_run_javascript(view, s, 0, (P)on_antwort, 0);
  }
  return 1;
}
static void js(const char *s) {
  O(wk, void, webkit_web_view_evaluate_javascript, P, const char *, long, const char *, const char *, P, P, P);
  if (webkit_web_view_evaluate_javascript) webkit_web_view_evaluate_javascript(view, s, -1, 0, 0, 0, 0, 0);
  else {
    F(wk, void, webkit_web_view_run_javascript, P, const char *, P, P, P);
    webkit_web_view_run_javascript(view, s, 0, 0, 0);
  }
}
// Webseiten erfahren beim Ablegen nur Dateinamen. Die vollstaendigen Pfade liest deshalb das Fenster selbst
// aus den abgelegten Daten und gibt sie an die Oberflaeche weiter.
static void on_ablage(P w, P ctx, int x, int y, P data, unsigned info, unsigned t, P d) {
  F(gtk, char **, gtk_selection_data_get_uris, P);
  F(gtk, char *, g_filename_from_uri, const char *, char **, P);
  F(gtk, void, g_free, P);
  F(gtk, void, g_strfreev, char **);
  char **u = gtk_selection_data_get_uris(data);
  if (!u) return;
  size_t n = 64, k = 0;
  for (int i = 0; u[i]; i++) n += strlen(u[i]) * 6 + 8;
  char *b = malloc(n);
  if (!b) return;
  k += sprintf(b + k, "window.ablage&&ablage([");
  int da = 0;
  for (int i = 0; u[i]; i++) {
    char *p = g_filename_from_uri(u[i], 0, 0);
    if (!p) continue;
    if (da++) b[k++] = ',';
    b[k++] = '"';
    for (const unsigned char *c = (unsigned char *)p; *c; c++) {
      if (*c == '"' || *c == '\\' || *c < 32) k += sprintf(b + k, "\\u%04x", *c);
      else b[k++] = (char)*c;
    }
    b[k++] = '"';
    g_free(p);
  }
  strcpy(b + k, "])");
  if (da) js(b);
  free(b);
  g_strfreev(u);
}
static P on_create(P v, P a, P d) { return 0; } // keine weiteren Fenster
static void on_crash(P v, int why, P d) {
  F(wk, void, webkit_web_view_load_uri, P, const char *);
  webkit_web_view_load_uri(view, start);
}
static int idle_end(P d) {
  ende();
  return 0;
}
// Endet das Hauptprogramm, schliesst sich die Leitung und damit auch das Fenster
static void *waechter(void *x) {
  char b[16];
  while (read(0, b, sizeof b) > 0) {}
  F(gtk, unsigned, g_idle_add, P, P);
  g_idle_add((P)idle_end, 0);
  sleep(3);
  _exit(0);
}

int main(int argc, char **argv) {
  if (argc < 2) return 2;
  start = argv[1];
  // Der schnellere Zeichenweg bleibt mit manchen Grafiktreibern (Nvidia) schwarz
  setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1", 0);
  const char *L[] = {"libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.37", 0};
  for (int i = 0; L[i] && !wk; i++) wk = dlopen(L[i], RTLD_NOW | RTLD_GLOBAL);
  gtk = dlopen("libgtk-3.so.0", RTLD_NOW | RTLD_GLOBAL);
  if (!wk || !gtk) {
    fprintf(stderr, "WebKitGTK fehlt: %s\n", dlerror());
    return 3;
  }
  F(gtk, void, g_set_prgname, const char *);
  F(gtk, void, g_set_application_name, const char *);
  F(gtk, int, gtk_init_check, int *, char ***);
  F(gtk, P, gtk_window_new, int);
  F(gtk, void, gtk_window_set_title, P, const char *);
  F(gtk, void, gtk_window_set_default_size, P, int, int);
  F(gtk, void, gtk_widget_set_size_request, P, int, int);
  F(gtk, void, gtk_window_set_default_icon_name, const char *);
  F(gtk, void, gtk_container_add, P, P);
  F(gtk, void, gtk_widget_show_all, P);
  F(gtk, void, gtk_widget_grab_focus, P);
  F(gtk, void, gtk_main, void);
  F(gtk, unsigned long, g_signal_connect_data, P, const char *, P, P, P, int);
  O(gtk, int, gdk_screen_width, void);
  O(gtk, int, gdk_screen_height, void);
  O(gtk, void, gtk_window_maximize, P);
  F(wk, P, webkit_web_context_new_ephemeral, void);
  F(wk, P, webkit_web_view_new_with_context, P);
  F(wk, void, webkit_web_view_load_uri, P, const char *);
  F(wk, P, webkit_web_view_get_settings, P);
  O(wk, P, webkit_web_context_get_website_data_manager, P);
  O(wk, void, webkit_website_data_manager_set_network_proxy_settings, P, int, P);
  O(wk, void, webkit_settings_set_hardware_acceleration_policy, P, int);
  O(wk, void, webkit_web_view_set_background_color, P, const double *);

  g_set_prgname("astronator"); // damit Taskleiste und Startmenue-Eintrag zusammenfinden
  g_set_application_name("Astronator");
  if (!gtk_init_check(0, 0)) {
    fprintf(stderr, "Keine grafische Oberfläche gefunden\n");
    return 3;
  }
  gtk_window_set_default_icon_name("astronator");
  P ctx = webkit_web_context_new_ephemeral(); // hinterlaesst keine Verlaufs- oder Zwischendaten
  if (webkit_web_context_get_website_data_manager && webkit_website_data_manager_set_network_proxy_settings)
    webkit_website_data_manager_set_network_proxy_settings(webkit_web_context_get_website_data_manager(ctx), 1, 0);
  view = webkit_web_view_new_with_context(ctx);
  P set = webkit_web_view_get_settings(view);
  if (webkit_settings_set_hardware_acceleration_policy) webkit_settings_set_hardware_acceleration_policy(set, 2);
  const double bg[4] = {16 / 255., 18 / 255., 21 / 255., 1};
  if (webkit_web_view_set_background_color) webkit_web_view_set_background_color(view, bg);
  win = gtk_window_new(0);
  gtk_window_set_title(win, "Astronator");
  int sw = gdk_screen_width ? gdk_screen_width() : 1920, sh = gdk_screen_height ? gdk_screen_height() : 1080;
  gtk_window_set_default_size(win, sw < 1440 ? sw * 95 / 100 : 1400, sh < 960 ? sh * 88 / 100 : 900);
  gtk_widget_set_size_request(view, 860, 520);
  if (sw < 1440 && gtk_window_maximize) gtk_window_maximize(win);
  gtk_container_add(win, view);
  g_signal_connect_data(win, "delete-event", (P)on_close, 0, 0, 0);
  g_signal_connect_data(view, "drag-data-received", (P)on_ablage, 0, 0, 0);
  g_signal_connect_data(view, "create", (P)on_create, 0, 0, 0);
  g_signal_connect_data(view, "web-process-terminated", (P)on_crash, 0, 0, 0);
  webkit_web_view_load_uri(view, start);
  gtk_widget_show_all(win);
  gtk_widget_grab_focus(view);
  pthread_t t;
  pthread_create(&t, 0, waechter, 0);
  gtk_main();
  _exit(0);
}
