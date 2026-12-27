// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"math"
	"slices"
)

// Schutz und Reparatur fuer Sternkerne: ein Stern ist in der Mitte am hellsten. Ein dunkler Kern mit hellem Ring ist
// immer ein Rechen- oder Aufnahmefehler (ausgebrannter Kern, ueberschiessendes Schaerfen, falsch entfernter Stern).

type loch struct {
	x0, y0, x1, y1 int // Umgebung samt Ring
	px             []int32
	ring           []float32 // Helligkeit des Rings je Kanal
}

func hell(im *Image) []float32 {
	o := make([]float32, im.W*im.H)
	k := 1 / float32(len(im.P))
	pfor(len(o), func(a, b int) {
		for i := a; i < b; i++ {
			var s float32
			for _, p := range im.P {
				s += p[i]
			}
			if s != s {
				s = 0
			}
			o[i] = s * k
		}
	})
	return o
}

// loecher sucht dunkle Sternkerne. minRing: so hell muss der Ring mindestens sein.
func loecher(im *Image, minRing, flach float64) []loch {
	w, h := im.W, im.H
	if w < 40 || h < 40 {
		return nil
	}
	l := hell(im)
	bg, sd := medMad(l, 500000)
	minRing = math.Max(minRing, bg+8*sd)
	done := make([]bool, w*h)
	var o []loch
	for _, r := range []int{2, 4, 8, 14} {
		if min(w, h) < 6*r {
			break
		}
		c := morph(morph(l, w, h, r, true), w, h, r, false) // schliesst alles, was schmaler als 2r+1 ist
		kand := make([]bool, w*h)
		pfor(len(l), func(a, b int) {
			for i := a; i < b; i++ {
				kand[i] = float64(c[i]) > minRing && float64(c[i]-l[i]) > .12*(float64(c[i])-bg)
			}
		})
		var q []int32
		for s := range kand {
			if !kand[s] || done[s] {
				continue
			}
			q = append(q[:0], int32(s))
			kand[s] = false
			x0, y0, x1, y1 := w, h, 0, 0
			for k := 0; k < len(q); k++ {
				i := int(q[k])
				x, y := i%w, i/w
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					if a, b := x+d[0], y+d[1]; a >= 0 && b >= 0 && a < w && b < h && kand[b*w+a] {
						kand[b*w+a] = false
						q = append(q, int32(b*w+a))
					}
				}
			}
			bw, bh := x1-x0+1, y1-y0+1
			if bw < 2 || bh < 2 || bw > 2*r+2 || bh > 2*r+2 || float64(len(q)) < .45*float64(bw*bh) || max(bw, bh) > 2*min(bw, bh)+1 {
				continue
			}
			if L, ok := pruefe(im, l, q, float64(x0+x1)/2, float64(y0+y1)/2, float64(max(bw, bh))/2, minRing, flach); ok {
				for _, i := range q {
					done[i] = true
				}
				o = append(o, L)
			}
		}
	}
	return o
}

// pruefe: Ring rundum hell, aussen wieder dunkel, Mitte deutlich dunkler als der Ring
func pruefe(im *Image, l []float32, q []int32, cx, cy, r, minRing, flach float64) (loch, bool) {
	const N = 24
	w, h := im.W, im.H
	tief := make([]float64, len(q))
	for k, i := range q {
		tief[k] = float64(l[i])
	}
	slices.Sort(tief)
	kern := tief[len(tief)/5]
	var pk, aussen, abst []float64
	var wo []int
	for k := 0; k < N; k++ {
		s, c := math.Sincos(float64(k) * 2 * math.Pi / N)
		best, bi := -1.0, 0
		tiefst := math.Inf(1)
		br := 0.0
		for t := r * .6; t <= r*3.2+5; t += .5 {
			x, y := int(cx+c*t+.5), int(cy+s*t+.5)
			if x < 0 || y < 0 || x >= w || y >= h {
				return loch{}, false
			}
			v := float64(l[y*w+x])
			if v > best && t <= r*1.8+2.5 {
				best, bi, br = v, y*w+x, t
				tiefst = v
			}
			if t > br {
				tiefst = math.Min(tiefst, v)
			}
		}
		pk, aussen, abst, wo = append(pk, best), append(aussen, tiefst), append(abst, br), append(wo, bi)
	}
	sp, sa := slices.Clone(pk), slices.Clone(aussen)
	slices.Sort(sp)
	slices.Sort(sa)
	ring, bg := sp[N/2], sa[N/2]
	if ring < minRing || ring-bg < .6*minRing || kern > bg+flach*(ring-bg) {
		return loch{}, false
	}
	// der Ring muss rundum etwa gleich hell sein und den Kern in gleichmaessigem Abstand umgeben
	if sp[1] < bg+.55*(ring-bg) || slices.Max(abst)-slices.Min(abst) > r*.9+2 {
		return loch{}, false
	}
	for k := 0; k < N/2; k++ {
		if s := abst[k] + abst[k+N/2]; s < 2*r || math.Abs(abst[k]-abst[k+N/2]) > .6*r+1.5 {
			return loch{}, false
		}
	}
	hellg, frei := 0, 0
	for k := range pk {
		if pk[k] > bg+.5*(ring-bg) {
			hellg++
		}
		if aussen[k] < bg+.35*(ring-bg) {
			frei++
		}
	}
	if hellg < N-3 || frei < N*2/3 {
		return loch{}, false
	}
	R := int(r*1.8 + 3)
	L := loch{x0: max(0, int(cx)-R), y0: max(0, int(cy)-R), x1: min(w-1, int(cx)+R+1), y1: min(h-1, int(cy)+R+1), px: slices.Clone(q)}
	for _, p := range im.P {
		var v []float32
		for _, i := range wo {
			v = append(v, p[i])
		}
		slices.Sort(v)
		L.ring = append(L.ring, v[N*3/4])
	}
	return L, true
}

// fuelle setzt den Kern auf die Helligkeit des Rings und glaettet den Uebergang
func (L *loch) fuelle(im *Image) {
	bw := L.x1 - L.x0 + 1
	m := make([]float32, bw*(L.y1-L.y0+1))
	for _, i := range L.px {
		m[(int(i)/im.W-L.y0)*bw+int(i)%im.W-L.x0] = 1
	}
	m = morph(m, bw, L.y1-L.y0+1, 1, true)
	for c, p := range im.P {
		for y := L.y0; y <= L.y1; y++ {
			for x := L.x0; x <= L.x1; x++ {
				if i := y*im.W + x; m[(y-L.y0)*bw+x-L.x0] > 0 && !(p[i] >= L.ring[c]) {
					p[i] = L.ring[c]
				}
			}
		}
	}
	// zwei leichte Glaettungen nur innerhalb des Kerns, nie dunkler als der Ring
	for it := 0; it < 2; it++ {
		for _, p := range im.P {
			for _, j := range L.px {
				i, x, y := int(j), int(j)%im.W, int(j)/im.W
				if x > 0 && y > 0 && x < im.W-1 && y < im.H-1 {
					p[i] = (p[i]*4 + p[i-1] + p[i+1] + p[i-im.W] + p[i+im.W]) / 8
				}
			}
		}
	}
}

// kerneReparieren fuellt alle dunklen Sternkerne und liefert ihre Zahl
func kerneReparieren(im *Image, lin bool) int {
	t, fl := .5, .9
	if lin {
		fl = .85
		t = .05 * pct(hell(im), .9999) // der Ring eines ausgebrannten Sterns gehoert zum Hellsten im Bild
	}
	n := 0
	for it := 0; it < 2; it++ {
		ls := loecher(im, t, fl)
		for i := range ls {
			ls[i].fuelle(im)
		}
		n = max(n, len(ls))
		if len(ls) == 0 {
			break
		}
	}
	return n
}

// kernSchutz entfernt Loecher, die ein Werkzeug neu erzeugt hat; was vorher schon dunkel war, bleibt unberuehrt
func kernSchutz(vor, nach *Image) int {
	if vor.W != nach.W || vor.H != nach.H {
		return 0
	}
	l := hell(vor)
	n := 0
	for _, L := range loecher(nach, 0, .72) {
		var k, rg float64
		ist := map[int32]bool{}
		for _, i := range L.px {
			k += float64(l[i]) / float64(len(L.px))
			ist[i] = true
		}
		m := 0.0
		for y := L.y0; y <= L.y1; y++ {
			for x := L.x0; x <= L.x1; x++ {
				if i := y*vor.W + x; !ist[int32(i)] {
					rg += float64(l[i])
					m++
				}
			}
		}
		if k > rg/math.Max(1, m) { // vorher war die Mitte heller als ihre Umgebung: also ein Stern
			L.fuelle(nach)
			n++
		}
	}
	return n
}

// nichtDunkler verhindert dunkle Hoefe: kein Punkt faellt unter das Dunkelste seiner urspruenglichen Umgebung
func nichtDunkler(vor, nach *Image, r int) {
	for c, p := range nach.P {
		q := slices.Clone(vor.P[c])
		_, sd := medMad(q, 300000)
		fillNaN(q)
		u := morph(q, vor.W, vor.H, max(1, r), false)
		s := float32(sd)
		pfor(len(p), func(a, b int) {
			for i := a; i < b; i++ {
				if p[i] < u[i]-s {
					p[i] = u[i] - s
				}
			}
		})
	}
}
