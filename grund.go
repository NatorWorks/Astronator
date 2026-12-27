// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"errors"
	"math"
	"slices"
)

// Himmelshintergrund entfernen: mit eigenem KI-Netz oder ueber Messpunkte (Aufbau wie bei GraXpert bekannt, eigene Umsetzung)

const kiG = 128

// feld: Hintergrundmodell je Kanal auf grobem Raster, Werte in den Zellmitten
type feld struct {
	w, h int
	p    [][]float32
}

// messen liefert den Median einer Umgebung; Sterne fallen dabei heraus
func messen(p []float32, W, H int, x, y float64, r int, buf []float32) (float64, bool) {
	buf = buf[:0]
	x0, y0 := int(x), int(y)
	for yy := max(0, y0-r); yy <= min(H-1, y0+r); yy++ {
		for xx := max(0, x0-r); xx <= min(W-1, x0+r); xx++ {
			if v := p[yy*W+xx]; v == v {
				buf = append(buf, v)
			}
		}
	}
	if len(buf) < 9 {
		return 0, false
	}
	return float64(median32(buf)), true
}
func messR(im *Image) int { return clampi(min(im.W, im.H)/120, 3, 24) }

// punkte schlaegt Messpunkte im freien Himmel vor
func punkte(im *Image, n int, tol float64) [][2]float64 {
	l := luma(im)
	st := float64(im.W) / float64(n)
	ny := max(2, int(math.Round(float64(im.H)/st)))
	type smp struct{ x, y, u, v, z float64 }
	var s []smp
	buf := make([]float32, 0, 4096)
	for j := 0; j < ny; j++ {
		for i := 0; i < n; i++ {
			x, y := (float64(i)+.5)*float64(im.W)/float64(n), (float64(j)+.5)*float64(im.H)/float64(ny)
			if z, ok := messen(l, im.W, im.H, x, y, messR(im), buf); ok {
				s = append(s, smp{x, y, x/float64(im.W)*2 - 1, y/float64(im.H)*2 - 1, z})
			}
		}
	}
	keep := s
	bs := make([]float64, 16)
	const ord, nk = 2, 6
	for it := 0; it < 10 && len(keep) >= nk*2; it++ {
		A, B := mat(nk), make([]float64, nk)
		for _, q := range keep {
			polyBasis(ord, q.u, q.v, bs)
			for i := 0; i < nk; i++ {
				for k := 0; k < nk; k++ {
					A[i][k] += bs[i] * bs[k]
				}
				B[i] += bs[i] * q.z
			}
		}
		for i := range A {
			A[i][i] += 1e-4 * float64(len(keep))
		}
		co, ok := solve(A, B)
		if !ok {
			break
		}
		rest := func(q smp) float64 {
			polyBasis(ord, q.u, q.v, bs)
			r := q.z
			for i := range co {
				r -= co[i] * bs[i]
			}
			return r
		}
		r := make([]float64, len(keep))
		for i, q := range keep {
			r[i] = rest(q)
		}
		md := median64(slices.Clone(r))
		for i := range r {
			r[i] = math.Abs(r[i] - md)
		}
		sd := 1.4826*median64(r) + 1e-9
		var k2 []smp
		for _, q := range s {
			if d := rest(q) - md; d < tol*sd && d > -3*tol*sd {
				k2 = append(k2, q)
			}
		}
		if len(k2) < nk*2 || len(k2) == len(keep) && it > 0 {
			break
		}
		keep = k2
	}
	o := make([][2]float64, len(keep))
	for i, q := range keep {
		o[i] = [2]float64{q.x, q.y}
	}
	return o
}

// ausPunkten legt eine glatte Flaeche durch die Messpunkte
func ausPunkten(im *Image, pt [][2]float64, art string, glatt float64) (*feld, error) {
	if len(pt) < 4 {
		return nil, errors.New("Setze mindestens vier Messpunkte in den freien Himmel.")
	}
	if len(pt) > 1500 {
		return nil, errors.New("Zu viele Messpunkte. Nimm höchstens 1500.")
	}
	n := len(pt)
	L := float64(max(im.W, im.H)) / 2
	xy := make([][2]float64, n)
	for i, q := range pt {
		xy[i] = [2]float64{(q[0] - float64(im.W)/2) / L, (q[1] - float64(im.H)/2) / L}
	}
	kern := func(r2 float64) float64 { // duenne Platte
		if r2 < 1e-18 {
			return 0
		}
		return r2 * math.Log(r2) / 2
	}
	lam, pol := math.Pow(10, -4+4.5*glatt), 3
	switch art {
	case "spline":
		kern = func(r2 float64) float64 { return r2 * math.Sqrt(r2) }
	case "kriging": // Gaussprozess mit Matern-Kovarianz, Mittelwert wird mitgeschaetzt
		kern = func(r2 float64) float64 {
			r := math.Sqrt(r2) * math.Sqrt(5) / .7
			return math.Exp(-r) * (1 + r + r*r/3)
		}
		lam, pol = math.Pow(10, -4+3.5*glatt), 1
	}
	if glatt <= 0 {
		lam = 1e-9
	}
	bas := func(q [2]float64) [3]float64 { return [3]float64{1, q[0], q[1]} }
	o := &feld{w: clampi(im.W/24, 24, 160), h: clampi(im.H/24, 24, 160)}
	N := n + pol
	for _, p := range im.P {
		buf := make([]float32, 0, 4096)
		A, B := mat(N), make([]float64, N)
		var mz, sz float64
		z := make([]float64, n)
		for i := range pt {
			v, ok := messen(p, im.W, im.H, clampf(pt[i][0], 0, float64(im.W-1)), clampf(pt[i][1], 0, float64(im.H-1)), messR(im), buf)
			if !ok {
				return nil, errors.New("Ein Messpunkt liegt außerhalb der Bilddaten. Bitte verschieben oder löschen.")
			}
			z[i] = v
			mz += v / float64(n)
		}
		for _, v := range z {
			sz += (v - mz) * (v - mz)
		}
		sz = math.Sqrt(sz/float64(n)) + 1e-12
		pfor(n, func(a, b int) {
			for i := a; i < b; i++ {
				for j := range xy {
					dx, dy := xy[i][0]-xy[j][0], xy[i][1]-xy[j][1]
					A[i][j] = kern(dx*dx + dy*dy)
				}
				A[i][i] += lam
				q := bas(xy[i])
				for j := 0; j < pol; j++ {
					A[i][n+j] = q[j]
				}
				B[i] = (z[i] - mz) / sz
			}
		})
		for i := range xy {
			q := bas(xy[i])
			for j := 0; j < pol; j++ {
				A[n+j][i] = q[j]
			}
		}
		co, ok := solveP(A, B)
		if !ok {
			return nil, errors.New("Die Messpunkte liegen ungünstig. Verteile sie über das ganze Bild.")
		}
		f := make([]float32, o.w*o.h)
		pfor(o.h, func(a, b int) {
			for y := a; y < b; y++ {
				for x := 0; x < o.w; x++ {
					q := [2]float64{((float64(x)+.5)/float64(o.w)*float64(im.W) - float64(im.W)/2) / L, ((float64(y)+.5)/float64(o.h)*float64(im.H) - float64(im.H)/2) / L}
					var s float64
					for i := range xy {
						dx, dy := q[0]-xy[i][0], q[1]-xy[i][1]
						s += co[i] * kern(dx*dx+dy*dy)
					}
					g := bas(q)
					for j := 0; j < pol; j++ {
						s += co[n+j] * g[j]
					}
					f[y*o.w+x] = float32(s*sz + mz)
				}
			}
		})
		o.p = append(o.p, f)
	}
	return o, nil
}

// solveP: Gauss-Elimination mit Zeilentausch, auf alle Kerne verteilt
func solveP(A [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	for k := 0; k < n; k++ {
		p := k
		for i := k + 1; i < n; i++ {
			if math.Abs(A[i][k]) > math.Abs(A[p][k]) {
				p = i
			}
		}
		if math.Abs(A[p][k]) < 1e-14 {
			return nil, false
		}
		A[k], A[p], b[k], b[p] = A[p], A[k], b[p], b[k]
		zeilen := func(x, y int) {
			for i := k + 1 + x; i < k+1+y; i++ {
				f := A[i][k] / A[k][k]
				if f == 0 {
					continue
				}
				r, s := A[i], A[k]
				for j := k + 1; j < n; j++ {
					r[j] -= f * s[j]
				}
				b[i] -= f * b[k]
			}
		}
		if n-k > 200 {
			pfor(n-k-1, zeilen)
		} else {
			zeilen(0, n-k-1)
		}
	}
	for k := n - 1; k >= 0; k-- {
		for j := k + 1; j < n; j++ {
			b[k] -= A[k][j] * b[j]
		}
		b[k] /= A[k][k]
	}
	return b, true
}

// luecken fuellt fehlende Rasterwerte von den Raendern her
func luecken(p []float32, w, h int) bool {
	for it := 0; it < w+h; it++ {
		fehlt, da := 0, false
		q := slices.Clone(p)
		for i, v := range p {
			if v == v {
				da = true
				continue
			}
			var s, n float32
			x, y := i%w, i/w
			for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				if a, b := x+d[0], y+d[1]; a >= 0 && b >= 0 && a < w && b < h {
					if u := p[b*w+a]; u == u {
						s += u
						n++
					}
				}
			}
			if n > 0 {
				q[i] = s / n
			} else {
				fehlt++
			}
		}
		copy(p, q)
		if !da {
			return false
		}
		if fehlt == 0 {
			return true
		}
	}
	return true
}

// kiHintergrund: das Netz sieht das ganze, stark verkleinerte Bild und liefert den Himmel ohne Nebel
func kiHintergrund(a *App, im *Image, glatt float64, ex [][4]float64) (*feld, error) {
	ein, aus := make([]float32, 3*kiG*kiG), make([]float32, 3*kiG*kiG)
	var m, s [3]float64
	for c := 0; c < 3; c++ {
		z := ein[c*kiG*kiG : (c+1)*kiG*kiG]
		if c >= len(im.P) {
			copy(z, ein[:kiG*kiG])
			m[c], s[c] = m[0], s[0]
			continue
		}
		p := im.P[c]
		pfor(kiG, func(ya, yb int) {
			buf := make([]float32, 0, 4096)
			for gy := ya; gy < yb; gy++ {
				for gx := 0; gx < kiG; gx++ {
					x0, x1 := gx*im.W/kiG, max((gx+1)*im.W/kiG, gx*im.W/kiG+1)
					y0, y1 := gy*im.H/kiG, max((gy+1)*im.H/kiG, gy*im.H/kiG+1)
					buf = buf[:0]
					st := 1 + (x1-x0)*(y1-y0)/3000
					for y := y0; y < min(y1, im.H); y++ {
						for x := x0 + y%st; x < min(x1, im.W); x += st {
							if v := p[y*im.W+x]; v == v {
								buf = append(buf, v)
							}
						}
					}
					i := gy*kiG + gx
					z[i] = nan32
					cx, cy := float64(x0+x1)/2, float64(y0+y1)/2
					aus := slices.ContainsFunc(ex, func(r [4]float64) bool {
						return cx > math.Min(r[0], r[2]) && cx < math.Max(r[0], r[2]) && cy > math.Min(r[1], r[3]) && cy < math.Max(r[1], r[3])
					})
					if len(buf) > 0 && !aus {
						z[i] = median32(buf)
					}
				}
			}
		})
		if !luecken(z, kiG, kiG) {
			return nil, errors.New("Zu wenig freier Hintergrund. Verkleinere die ausgeschlossenen Bereiche.")
		}
		q := slices.Clone(z)
		md := float64(median32(q))
		for i, v := range z {
			q[i] = float32(math.Abs(float64(v) - md))
		}
		m[c], s[c] = md, math.Max(1.4826*float64(median32(q)), 1e-6*math.Max(1e-3, math.Abs(md)))
		for i, v := range z {
			z[i] = float32(clampf(.35+.15*math.Asinh((float64(v)-md)/s[c]), 0, 1))
		}
	}
	if !a.gpuAn() || !gpu.rechne(a, "hintergrund", ein, aus, kiG, kiG) {
		if err := kiCPU("hintergrund", ein, aus, kiG, kiG); err != nil {
			return nil, err
		}
	}
	o := &feld{w: kiG, h: kiG}
	for c := range im.P {
		f := make([]float32, kiG*kiG)
		for i := range f {
			v := aus[c*kiG*kiG+i]
			if len(im.P) == 1 {
				v = (aus[i] + aus[kiG*kiG+i] + aus[2*kiG*kiG+i]) / 3
			}
			f[i] = float32(m[c] + s[c]*math.Sinh((clampf(float64(v), 0, 1)-.35)/.15))
		}
		// Rand gespiegelt fortsetzen, sonst zieht das Glaetten die Ecken zur Mitte
		sg := 1.5 + 14*glatt
		R := int(3*sg) + 1
		W := kiG + 2*R
		g := make([]float32, W*W)
		wo := func(i int) (int, bool) {
			if i < 0 {
				return -i, true
			}
			if i >= kiG {
				return 2*kiG - 2 - i, true
			}
			return i, false
		}
		for y := 0; y < W; y++ {
			for x := 0; x < W; x++ {
				xi, a := wo(x - R)
				yi, b := wo(y - R)
				xi, yi = clampi(xi, 0, kiG-1), clampi(yi, 0, kiG-1)
				v := f[yi*kiG+xi]
				if a || b { // Punktspiegelung am Rand erhaelt die Steigung
					xr, yr := clampi(x-R, 0, kiG-1), clampi(y-R, 0, kiG-1)
					v = 2*f[yr*kiG+xr] - v
				}
				g[y*W+x] = v
			}
		}
		g = gaussBlur(g, W, W, sg)
		for y := 0; y < kiG; y++ {
			copy(f[y*kiG:(y+1)*kiG], g[(y+R)*W+R:])
		}
		o.p = append(o.p, f)
	}
	return o, nil
}

// anwenden zieht das Modell ab, teilt dadurch oder zeigt es selbst
func (f *feld) anwenden(im *Image, div, zeigen bool) {
	for c, p := range im.P {
		g := f.p[c]
		lvl := float64(median32(slices.Clone(g)))
		pfor(im.H, func(a, b int) {
			for y := a; y < b; y++ {
				gy := (float64(y)+.5)/float64(im.H)*float64(f.h) - .5
				for x := 0; x < im.W; x++ {
					i := y*im.W + x
					m := gridAt(g, f.w, f.h, (float64(x)+.5)/float64(im.W)*float64(f.w)-.5, gy)
					switch {
					case zeigen:
						p[i] = m
					case div:
						if float64(m) > lvl*.05 && m > 1e-7 {
							p[i] *= float32(lvl) / m
						}
					default:
						p[i] -= m - float32(lvl)
					}
				}
			}
		})
	}
}

// hintergrund ist das Werkzeug fuer die Oberflaeche
func hintergrund(a *App, im *Image, g Args) error {
	div, zeigen, glatt := g.S["mode"] == "div", g.S["zeigen"] == "1", clampf(g.f("glatt", .2), 0, 1)
	var f *feld
	var err error
	switch m := g.S["method"]; m {
	case "", "ki":
		f, err = kiHintergrund(a, im, glatt, g.Rects)
	case "rbf", "spline", "kriging":
		pt := g.Punkte
		if len(pt) == 0 {
			pt = punkte(im, clampi(int(g.f("n", 12)), 3, 40), g.f("tol", 2))
		}
		f, err = ausPunkten(im, pt, m, glatt)
	default: // glatte Flaeche
		var vor *Image
		if zeigen {
			vor = im.clone()
		}
		if err := removeBG(im, clampi(int(g.f("order", 2)), 1, 4), g.f("tol", 2.5), div && !zeigen, g.Rects, m == "flaeche"); err != nil || !zeigen {
			return err
		}
		for c, p := range im.P {
			md, _ := medMad(vor.P[c], 300000)
			for i := range p {
				p[i] = vor.P[c][i] - p[i] + float32(md)
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	f.anwenden(im, div, zeigen)
	return nil
}
