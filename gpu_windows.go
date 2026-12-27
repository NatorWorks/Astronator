// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

/*
#cgo CFLAGS: -I${SRCDIR}/gpu/include
int gpu_helfer(int auchcpu);
*/
import "C"
import (
	"os"
	"os/exec"
	"syscall"
)

// unter Windows ist der Helfer dasselbe Programm mit besonderem Aufruf
func gpuBefehl() *exec.Cmd {
	p, err := os.Executable()
	if err != nil {
		return nil
	}
	c := exec.Command(p, "--gpu-helfer")
	if os.Getenv("ASTRONATOR_GPU") != "" {
		c.Args = append(c.Args, "auch-cpu")
	}
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}
func gpuHauptprogramm() {
	if len(os.Args) > 1 && os.Args[1] == "--gpu-helfer" {
		k := 0
		if len(os.Args) > 2 {
			k = 1
		}
		os.Exit(int(C.gpu_helfer(C.int(k))))
	}
}
