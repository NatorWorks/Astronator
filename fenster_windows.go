// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

/*
#cgo LDFLAGS: -lole32 -luser32 -lgdi32 -ladvapi32
#include "fenster_windows.h"
*/
import "C"
import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

func wstr(s string) *C.wchar_t {
	p, _ := syscall.UTF16PtrFromString(s)
	return (*C.wchar_t)(unsafe.Pointer(p))
}

// zeigeFenster blockiert, bis das Programmfenster geschlossen ist (muss im Hauptthread laufen)
func zeigeFenster(url string, _ <-chan struct{}) bool {
	d := os.Getenv("LocalAppData")
	if d == "" {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Astronator", "Fenster")
	os.MkdirAll(d, 0o755)
	u, dd := wstr(url), wstr(d)
	switch C.fenster_zeigen(u, dd) {
	case 0:
		return true
	case 1:
		if C.fenster_fehlt() != 0 {
			oeffneExtern("https://developer.microsoft.com/microsoft-edge/webview2/")
		}
		return true
	}
	C.fenster_fehler()
	return false
}
func schliesseFenster() { C.fenster_schliessen() }

func oeffneExtern(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
