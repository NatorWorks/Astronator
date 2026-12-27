// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"math"
	"sync"
)

// liveT ist die Vorschau waehrend des Rechnens: jedes ausgerichtete Bild kommt sofort in einen verkleinerten Mittelwert.
// Das endgueltige Ergebnis entsteht davon unabhaengig aus den vollen Daten.
type liveT struct {
	mu       sync.Mutex
	im       *Image    // aktuelles Mittel
	sum, cnt []float32 // Summen und Gewichte, Kanaele hintereinander
	ref      []float64 // Himmel je Kanal im ersten Bild
	n, total int
	rev      int64
	text     string
	r0       float64 // Rauschen des ersten Bilds
	rausch   float64
	cache    viewCache
}

const liveMax = 1400

func (l *liveT) neu(total int, text string) {
	l.mu.Lock()
	l.im, l.sum, l.cnt, l.ref, l.n, l.total, l.text, l.r0, l.rausch = nil, nil, nil, nil, 0, total, text, 0, 0
	l.rev++
	l.mu.Unlock()
}

// kleiner verkleinert auf hoechstens liveMax Punkte Breite
func kleiner(im *Image) *Image {
	for im.W > liveMax || im.H > liveMax {
		im = half(im)
	}
	return im
}

// zeige setzt ein einzelnes Bild als Vorschau (beim Kalibrieren)
func (l *liveT) zeige(im *Image, n int) {
	k := kleiner(im)
	if k == im {
		k = im.clone()
	}
	l.mu.Lock()
	if n >= l.n {
		l.im, l.n = k, n
		l.rev++
	}
	l.mu.Unlock()
}

// dazu nimmt ein ausgerichtetes Bild in den laufenden Stapel auf
func (l *liveT) dazu(im *Image, faktor float64) {
	k := kleiner(im)
	nc, n := len(k.P), k.W*k.H
	bg := make([]float64, nc)
	for c, p := range k.P {
		bg[c], _ = medMad(p, 60000)
	}
	if !(faktor > .05 && faktor < 20) {
		faktor = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.sum) != nc*n {
		l.sum, l.cnt, l.ref, l.n = make([]float32, nc*n), make([]float32, nc*n), bg, 0
	}
	o := newImage(k.W, k.H, nc)
	for c, p := range k.P {
		s, w, q := l.sum[c*n:(c+1)*n], l.cnt[c*n:(c+1)*n], o.P[c]
		f, d := float32(faktor), float32(l.ref[c]-bg[c]*faktor)
		pfor(n, func(a, b int) {
			for i := a; i < b; i++ {
				if v := p[i]; v == v {
					v = v*f + d
					// grobe Ausreisser (Satelliten) daempfen, sobald genug Bilder da sind
					if w[i] >= 4 {
						m := s[i] / w[i]
						t := max((m-float32(l.ref[c]))*.6, 0) + float32(l.r0)*7 + 1e-6
						v = min(max(v, m-t), m+t)
					}
					s[i] += v
					w[i]++
				}
				if w[i] > 0 {
					q[i] = s[i] / w[i]
				} else {
					q[i] = nan32
				}
			}
		})
	}
	l.n++
	l.im = o
	l.rausch = pixNoise(o.P[min(1, nc-1)], o.W, o.H)
	if l.n == 1 {
		l.r0 = l.rausch
	}
	l.rev++
}

type liveInfo struct {
	Rev, N, Total, W, H int
	Text                string
	Ruhe                int // um wie viel Prozent das Rauschen gesunken ist
}

func (l *liveT) info() *liveInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.im == nil {
		return nil
	}
	i := &liveInfo{Rev: int(l.rev), N: l.n, Total: l.total, W: l.im.W, H: l.im.H, Text: l.text}
	if l.r0 > 0 && l.n > 1 {
		i.Ruhe = int(math.Round(100 * clampf(1-l.rausch/l.r0, 0, 1)))
	}
	return i
}
func (l *liveT) bild() (*Image, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.im, l.rev
}
