// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// gpuT spricht mit dem Rechenhelfer fuer die Grafikkarte (gpu/gpu.c). Der Helfer ist ein eigener Prozess:
// haengt oder stuerzt der Treiber ab, rechnet Astronator auf dem Prozessor weiter.
type gpuT struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	name   string
	grund  string // warum keine Grafikkarte benutzt wird
	da     bool
	netze  map[string]uint32
	probe  bool // Selbsttest gelaufen
	schnel bool // Selbsttest: richtig und schneller als der Prozessor
	msg    string
}

var gpu gpuT

func (g *gpuT) starten() {
	if g.cmd != nil || g.grund != "" {
		return
	}
	c := gpuBefehl()
	if c == nil {
		g.grund = "der GPU-Helfer fehlt"
		return
	}
	in, e1 := c.StdinPipe()
	out, e2 := c.StdoutPipe()
	if e1 != nil || e2 != nil || c.Start() != nil {
		g.grund = "der GPU-Helfer startet nicht"
		return
	}
	g.cmd, g.in, g.out, g.netze = c, in, bufio.NewReaderSize(out, 1<<20), map[string]uint32{}
	var z string
	if err := g.frist(20*time.Second, func() (e error) { z, e = g.out.ReadString('\n'); return }); err != nil {
		g.weg("der Grafiktreiber antwortet nicht")
		return
	}
	z = strings.TrimSpace(z)
	if n, ok := strings.CutPrefix(z, "OK "); ok {
		g.name, g.da = n, true
		return
	}
	g.weg(strings.TrimPrefix(z, "NEIN "))
}

// frist bricht ab, wenn der Treiber haengt; der Helfer wird dann beendet und das Lesen endet
func (g *gpuT) frist(d time.Duration, f func() error) error {
	ch := make(chan error, 1)
	go func() { ch <- f() }()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case e := <-ch:
		return e
	case <-t.C:
		g.cmd.Process.Kill()
		<-ch
		return errors.New("Zeitüberschreitung")
	}
}
func (g *gpuT) weg(grund string) {
	g.da, g.grund = false, grund
	if g.cmd != nil {
		g.in.Close()
		c := g.cmd
		g.cmd = nil
		go func() { time.Sleep(time.Second); c.Process.Kill() }()
		go c.Wait()
	}
}
func bytesOf(f []float32) []byte { return unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), len(f)*4) }

func (g *gpuT) befehl(a, b, c, d uint32, daten []byte, aus []byte) error {
	k := make([]byte, 16)
	for i, v := range []uint32{a, b, c, d} {
		binary.LittleEndian.PutUint32(k[i*4:], v)
	}
	return g.frist(60*time.Second, func() error {
		if _, e := g.in.Write(k); e != nil {
			return e
		}
		if _, e := g.in.Write(daten); e != nil {
			return e
		}
		if _, e := io.ReadFull(g.out, k[:4]); e != nil {
			return e
		}
		if binary.LittleEndian.Uint32(k) != 1 {
			return errors.New("Rechenfehler")
		}
		if aus == nil {
			return nil
		}
		_, e := io.ReadFull(g.out, aus)
		return e
	})
}
func (g *gpuT) netz(name string) (uint32, error) {
	if id, ok := g.netze[name]; ok {
		return id, nil
	}
	id, d := uint32(len(g.netze)), kiDaten(name)
	if err := g.befehl(1, id, uint32(len(d)), 0, d, nil); err != nil {
		return 0, err
	}
	g.netze[name] = id
	return id, nil
}
func (g *gpuT) rechne1(name string, ein, aus []float32, h, w int) error {
	id, err := g.netz(name)
	if err != nil {
		return err
	}
	return g.befehl(2, id, uint32(h), uint32(w), bytesOf(ein), bytesOf(aus))
}

// rechne liefert false, wenn der Prozessor rechnen soll
func (g *gpuT) rechne(a *App, name string, ein, aus []float32, h, w int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.da || g.probe && !g.schnel {
		return false
	}
	if !g.probe {
		g.selbsttest(a)
		if !g.schnel {
			return false
		}
	}
	if err := g.rechne1(name, ein, aus, h, w); err != nil {
		g.weg("ausgefallen: " + err.Error())
		a.logf("warn", "Die Grafikkarte ist ausgefallen. Die KI rechnet auf dem Prozessor weiter.")
		return false
	}
	return true
}

// selbsttest vergleicht Ergebnis und Tempo mit dem Prozessor, denn manche Treiber rechnen falsch oder sehr langsam
func (g *gpuT) selbsttest(a *App) {
	g.probe = true
	const T = 384
	r := rand.New(rand.NewSource(1))
	x, y, z := make([]float32, 3*T*T), make([]float32, 3*T*T), make([]float32, 3*T*T)
	for i := range x {
		x[i] = r.Float32() * .6
	}
	err := g.rechne1("rauschen", x, y, T, T) // erster Lauf: Treiber uebersetzt noch
	t := time.Now()
	if err == nil {
		err = g.rechne1("rauschen", x, y, T, T)
	}
	tg := time.Since(t)
	if err != nil {
		g.weg("Selbsttest fehlgeschlagen: " + err.Error())
		a.logf("warn", "Grafikkarte %s: Selbsttest fehlgeschlagen. Die KI rechnet auf dem Prozessor.", g.name)
		return
	}
	t = time.Now()
	if kiCPU("rauschen", x, z, T, T) != nil {
		return
	}
	tc := time.Duration(float64(time.Since(t)) / math.Max(1, float64(runtime.NumCPU())*.6)) // der Prozessor rechnet mehrere Kacheln zugleich
	var mx float64
	for i := range y {
		mx = math.Max(mx, math.Abs(float64(y[i]-z[i])))
	}
	switch {
	case !(mx < .003):
		g.weg("der Treiber rechnet ungenau")
		a.logf("warn", "Grafikkarte %s rechnet ungenau. Die KI rechnet auf dem Prozessor.", g.name)
	case tg > tc && os.Getenv("ASTRONATOR_GPU") != "immer":
		g.grund = "der Prozessor ist schneller"
		a.logf("info", "Grafikkarte %s ist langsamer als der Prozessor. Die KI rechnet auf dem Prozessor.", g.name)
	default:
		g.schnel = true
		a.logf("ok", "KI rechnet auf der Grafikkarte %s, %.1f-mal so schnell wie der Prozessor", g.name, float64(tc)/float64(tg))
	}
}

// info beschreibt den Stand fuer die Oberflaeche
func (g *gpuT) info() string {
	if !g.mu.TryLock() {
		return g.msg
	}
	defer g.mu.Unlock()
	switch {
	case g.da && (!g.probe || g.schnel):
		g.msg = g.name
	case g.da:
		g.msg = fmt.Sprintf("%s: %s", g.name, g.grund)
	case g.grund != "":
		g.msg = "– " + g.grund
	default:
		g.msg = ""
	}
	return g.msg
}
func (g *gpuT) ende() {
	if g.mu.TryLock() {
		defer g.mu.Unlock()
		if g.cmd != nil {
			g.cmd.Process.Kill()
		}
	}
}
