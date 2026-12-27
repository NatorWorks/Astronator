// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func sucheProgramme() (o []programm) {
	var d []string
	for _, k := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if v := os.Getenv(k); v != "" {
			d = append(d, v)
		}
	}
	if v := os.Getenv("LocalAppData"); v != "" {
		d = append(d, filepath.Join(v, "Programs"), v)
	}
	for _, q := range [][2]string{
		{"darktable", `darktable\bin\darktable.exe`}, {"RawTherapee", `RawTherapee\*\rawtherapee.exe`}, {"RawTherapee", `RawTherapee*\rawtherapee.exe`},
		{"ART", `ART\*\ART.exe`}, {"ART", `ART\ART.exe`}, {"GIMP", `GIMP 3\bin\gimp-3*.exe`}, {"GIMP", `GIMP 2\bin\gimp-2.*.exe`},
		{"Adobe Photoshop", `Adobe\Adobe Photoshop*\Photoshop.exe`}, {"Lightroom Classic", `Adobe\Adobe Lightroom Classic\Lightroom.exe`},
		{"Affinity Photo 2", `Affinity\Photo 2\Photo.exe`}, {"Affinity Photo", `Affinity\Photo\Photo.exe`}, {"Affinity", `Affinity\Affinity\Affinity.exe`},
		{"DxO PhotoLab", `DxO\DxO PhotoLab*\DxO.PhotoLab.exe`}, {"Capture One", `Capture One\Capture One*\CaptureOne.exe`}, {"Capture One", `Phase One\Capture One*\CaptureOne.exe`},
		{"Luminar Neo", `Skylum\Luminar Neo\Luminar Neo.exe`}, {"ON1 Photo RAW", `ON1\ON1 Photo RAW*\ON1 Photo RAW*.exe`},
		{"Krita", `Krita*\bin\krita.exe`}, {"digiKam", `digiKam\digikam.exe`}, {"IrfanView", `IrfanView\i_view64.exe`}, {"XnView MP", `XnViewMP\xnviewmp.exe`},
		{"PaintShop Pro", `Corel\Corel PaintShop Pro*\*\Corel PaintShop Pro.exe`}, {"Topaz Photo AI", `Topaz Labs LLC\Topaz Photo AI\Topaz Photo AI.exe`},
		{"Siril", `Siril\bin\siril.exe`}, {"PixInsight", `PixInsight\bin\PixInsight.exe`}, {"GraXpert", `GraXpert*\GraXpert*.exe`}, {"ASIStudio", `ASIStudio\ASIFitsView.exe`},
	} {
		for _, b := range d {
			m, _ := filepath.Glob(filepath.Join(b, q[1]))
			if len(m) > 0 {
				o = append(o, vorgabe(q[0], []string{m[len(m)-1], "{}"}))
			}
		}
	}
	for _, b := range d { // eigene Programmfamilie
		m, _ := filepath.Glob(filepath.Join(b, "*nator", "*nator.exe"))
		for _, p := range m {
			o = append(o, vorgabe(strings.TrimSuffix(filepath.Base(p), ".exe"), []string{p, "{}"}))
		}
	}
	return
}
func starteProgramm(arg []string) error {
	c := exec.Command(arg[0], arg[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x8 | 0x200} // DETACHED_PROCESS, eigene Prozessgruppe
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
func istProgramm(p string, st os.FileInfo) bool {
	return !st.IsDir() && strings.EqualFold(filepath.Ext(p), ".exe")
}

var k32 = syscall.NewLazyDLL("kernel32.dll")

func speicherGB() float64 {
	var m struct {
		l, load                 uint32
		total, a, b, c, d, e, f uint64
	}
	m.l = uint32(unsafe.Sizeof(m))
	if r, _, _ := k32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return float64(m.total) / 1e9
}
func frei(p string) float64 {
	q, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return -1
	}
	var n uint64
	if r, _, _ := k32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&n)), 0, 0); r == 0 {
		return -1
	}
	return float64(n)
}
