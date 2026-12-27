// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
)

var (
	fensterMu   sync.Mutex
	fensterProz *exec.Cmd
	fensterPipe io.WriteCloser
)

// zeigeFenster startet das Programmfenster und wartet, bis es geschlossen ist
func zeigeFenster(url string, _ <-chan struct{}) bool {
	if p := hilfsprogramm("astronator-fenster"); p != "" {
		c := exec.Command(p, url)
		c.Stderr = os.Stderr
		in, err := c.StdinPipe()
		if err != nil {
			return false
		}
		fensterMu.Lock()
		err = c.Start()
		fensterProz, fensterPipe = c, in
		fensterMu.Unlock()
		if err != nil {
			return false
		}
		err = c.Wait()
		var x *exec.ExitError
		if errors.As(err, &x) && x.ExitCode() == 3 {
			fehltHinweis()
		}
		return true
	}
	fmt.Fprintln(os.Stderr, "astronator-fenster fehlt, bitte Astronator neu installieren")
	return true
}
func schliesseFenster() {
	fensterMu.Lock()
	defer fensterMu.Unlock()
	if fensterPipe != nil {
		fensterPipe.Close()
	}
}

func fehltHinweis() {
	t := "Für das Programmfenster fehlt die Systemkomponente WebKitGTK.\n\nDebian, Ubuntu, Mint:  sudo apt install libwebkit2gtk-4.1-0\nFedora:  sudo dnf install webkit2gtk4.1"
	fmt.Fprintln(os.Stderr, t)
	for _, c := range [][]string{{"zenity", "--error", "--title=Astronator", "--text=" + t}, {"kdialog", "--title", "Astronator", "--error", t}, {"xmessage", t}} {
		if exec.Command(c[0], c[1:]...).Run() == nil {
			return
		}
	}
}

func oeffneExtern(url string) error {
	c := exec.Command("xdg-open", url)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
