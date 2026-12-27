// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"os"
	"os/exec"
)

func gpuBefehl() *exec.Cmd {
	if p := hilfsprogramm("astronator-gpu"); p != "" {
		if e := os.Getenv("ASTRONATOR_GPU"); e != "" { // nur zum Testen: auch Software-Treiber zulassen
			return exec.Command(p, "auch-cpu")
		}
		return exec.Command(p)
	}
	return nil
}
func gpuHauptprogramm() {}
