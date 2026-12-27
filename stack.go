// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------- Ausschlussverfahren ----------
type rejector struct {
	mode   string
	lo, hi float64
	iter   int
	floor  float64 // Mindestrauschen, wichtig bei wenigen Bildern
}

func meanStd(v []float32) (float64, float64) {
	var s float64
	for _, x := range v {
		s += float64(x)
	}
	m := s / float64(len(v))
	s = 0
	for _, x := range v {
		d := float64(x) - m
		s += d * d
	}
	return m, math.Sqrt(s / float64(max(1, len(v)-1)))
}

// bounds liefert den gueltigen Wertebereich; sc ist Arbeitsspeicher
func (r *rejector) bounds(v, sc []float32) (float32, float32) {
	n := len(v)
	mode := r.mode
	if mode == "auto" {
		mode = "winsor"
		if n < 10 {
			mode = "mad"
		}
	}
	lo, hi := float32(math.Inf(-1)), float32(math.Inf(1))
	if n < 3 || mode == "none" {
		return lo, hi
	}
	s := sc[:n]
	copy(s, v)
	switch mode {
	case "mad":
		m := median32(s)
		for i, x := range v {
			s[i] = float32(math.Abs(float64(x - m)))
		}
		d := 1.4826 * float64(median32(s))
		d *= 1 + 2/float64(n) // MAD unterschaetzt bei wenigen Werten
		d = math.Max(d, r.floor)
		return m - float32(r.lo*d), m + float32(r.hi*d)
	case "sigma":
		for it := 0; it < r.iter && len(s) > 2; it++ {
			_, sd := meanStd(s)
			m := median32(s)
			sd = math.Max(sd, r.floor*.5)
			lo, hi = m-float32(r.lo*sd), m+float32(r.hi*sd)
			k := 0
			for _, x := range s {
				if x >= lo && x <= hi {
					s[k] = x
					k++
				}
			}
			if k == len(s) {
				break
			}
			s = s[:k]
		}
	case "winsor":
		for it := 0; it < r.iter && len(s) > 2; it++ {
			m := median32(s)
			// robuster Startwert fuer sigma, dann Werte auf 1.5 sigma begrenzen
			var ad float64
			for _, x := range s {
				ad += math.Abs(float64(x - m))
			}
			sd := math.Max(1.2533*ad/float64(len(s)), 1e-12)
			for j := 0; j < 6; j++ {
				a, b := float64(m)-1.5*sd, float64(m)+1.5*sd
				var q, q2 float64
				for _, x := range s {
					y := math.Min(math.Max(float64(x), a), b)
					q += y
					q2 += y * y
				}
				k := float64(len(s))
				ns := 1.134 * math.Sqrt(math.Max(0, (q2-q*q/k)/(k-1)))
				if math.Abs(ns-sd) < .001*sd {
					sd = ns
					break
				}
				sd = ns
			}
			sd = math.Max(sd*(1+2/float64(len(s))), r.floor*.8)
			lo, hi = m-float32(r.lo*sd), m+float32(r.hi*sd)
			k := 0
			for _, x := range s {
				if x >= lo && x <= hi {
					s[k] = x
					k++
				}
			}
			if k == len(s) {
				break
			}
			s = s[:k]
		}
	case "linfit":
		slices.Sort(s)
		for it := 0; it < r.iter && len(s) > 3; it++ {
			k := float64(len(s))
			var sx, sy, sxx, sxy float64
			for i, x := range s {
				f := float64(i)
				sx += f
				sy += float64(x)
				sxx += f * f
				sxy += f * float64(x)
			}
			b := (k*sxy - sx*sy) / (k*sxx - sx*sx)
			a := (sy - b*sx) / k
			var ad float64
			for i, x := range s {
				ad += math.Abs(float64(x) - a - b*float64(i))
			}
			ad = math.Max(ad/k, r.floor*.3)
			i0, i1 := 0, len(s)
			for i0 < i1-3 && a+b*float64(i0)-float64(s[i0]) > r.lo*ad*1.5 {
				i0++
			}
			for i1 > i0+3 && float64(s[i1-1])-a-b*float64(i1-1) > r.hi*ad*1.5 {
				i1--
			}
			if i0 == 0 && i1 == len(s) {
				break
			}
			s = s[i0:i1]
		}
		return s[0], s[len(s)-1]
	}
	return lo, hi
}

// ---------- Leinwand ----------
func (a *App) cometShift(fs []*Frame) error {
	for _, f := range fs {
		f.match.Inv.DX, f.match.Inv.DY = 0, 0
	}
	if a.Set.RegMode != "comet" {
		return nil
	}
	var t, x, y []float64
	var ref *Frame
	for _, f := range fs {
		if f.ID == a.refID {
			ref = f
		}
		if f.Mark != nil {
			u, v := f.match.Fwd.at(f.Mark[0], f.Mark[1])
			t = append(t, float64(f.TimeMS)/1000)
			x = append(x, u)
			y = append(y, v)
		}
	}
	if len(t) < 2 || slices.Max(t)-slices.Min(t) < 1 {
		return errors.New("Für die Kometen-Registrierung den Kometen in mindestens zwei Lights mit unterschiedlicher Aufnahmezeit markieren (Light anklicken, dann „Komet markieren“).")
	}
	if ref == nil {
		ref = fs[0]
	}
	sl := func(q []float64) float64 {
		var st, sq, stt, stq float64
		n := float64(len(t))
		for i := range t {
			u := t[i] - t[0]
			st += u
			sq += q[i]
			stt += u * u
			stq += u * q[i]
		}
		return (n*stq - st*sq) / (n*stt - st*st)
	}
	vx, vy := sl(x), sl(y)
	for _, f := range fs {
		d := float64(f.TimeMS-ref.TimeMS) / 1000
		f.match.Inv.DX, f.match.Inv.DY = vx*d, vy*d
	}
	a.logf("info", "Kometenbewegung: %.1f Pixel pro Stunde", math.Hypot(vx, vy)*3600)
	return nil
}

func (f *Frame) toRef(x, y float64) (float64, float64) {
	u, v := f.match.Fwd.at(x, y)
	return u - f.match.Inv.DX, v - f.match.Inv.DY
}

func (a *App) makeCanvas(fs []*Frame, ref *Frame, scale float64) (Canvas, error) {
	x0, y0, x1, y1 := 0.0, 0.0, float64(ref.cal.W), float64(ref.cal.H)
	switch a.Set.Canvas {
	case "union":
		for _, f := range fs {
			for i := 0; i <= 8; i++ {
				for _, e := range [][2]float64{{float64(i) / 8, 0}, {float64(i) / 8, 1}, {0, float64(i) / 8}, {1, float64(i) / 8}} {
					x, y := f.toRef(e[0]*float64(f.cal.W), e[1]*float64(f.cal.H))
					x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
				}
			}
		}
	case "inter":
		const g = 16
		gw, gh := ref.cal.W/g, ref.cal.H/g
		cov := make([]bool, gw*gh)
		for i := range cov {
			X, Y := float64(i%gw*g+g/2), float64(i/gw*g+g/2)
			cov[i] = true
			for _, f := range fs {
				u, v := f.match.Inv.at(X, Y)
				if u < g/2 || v < g/2 || u > float64(f.cal.W-g/2) || v > float64(f.cal.H-g/2) {
					cov[i] = false
					break
				}
			}
		}
		l, t, r, b := 0, 0, gw, gh
		miss := func(xa, ya, xb, yb int) float64 {
			n, m := 0, 0
			for y := ya; y < yb; y++ {
				for x := xa; x < xb; x++ {
					n++
					if !cov[y*gw+x] {
						m++
					}
				}
			}
			return float64(m) / float64(max(1, n))
		}
		for l < r && t < b {
			e := []float64{miss(l, t, l+1, b), miss(r-1, t, r, b), miss(l, t, r, t+1), miss(l, b-1, r, b)}
			k := 0
			for i := range e {
				if e[i] > e[k] {
					k = i
				}
			}
			if e[k] == 0 {
				break
			}
			switch k {
			case 0:
				l++
			case 1:
				r--
			case 2:
				t++
			case 3:
				b--
			}
		}
		if r-l < 4 || b-t < 4 {
			return Canvas{}, errors.New("Die Aufnahmen haben keinen gemeinsamen Bereich. Wähle als Bildfeld „Referenz“ oder „Alles (Mosaik)“.")
		}
		x0, y0, x1, y1 = float64(l*g), float64(t*g), float64(r*g), float64(b*g)
	}
	x0, y0 = math.Floor(x0), math.Floor(y0)
	c := Canvas{X0: x0, Y0: y0, S: scale, W: int(math.Ceil((x1 - x0) * scale)), H: int(math.Ceil((y1 - y0) * scale))}
	if float64(c.W)*float64(c.H) > 1.2e9 || c.W > 60000 || c.H > 60000 {
		return c, fmt.Errorf("Das Bildfeld wäre %d×%d Pixel groß. Vermutlich ist ein Bild falsch registriert oder die Skalierung zu hoch.", c.W, c.H)
	}
	return c, nil
}
func (c Canvas) toRef(X, Y float64) (float64, float64) {
	return (X+.5)/c.S - .5 + c.X0, (Y+.5)/c.S - .5 + c.Y0
}

// ---------- Verformen ----------
type kernel struct {
	n   int
	lut []float32
}

func makeKernel(name string) kernel {
	f, n := func(x float64) float64 { return math.Max(0, 1-math.Abs(x)) }, 2
	switch name {
	case "cubic":
		n = 4
		f = func(x float64) float64 {
			x = math.Abs(x)
			if x < 1 {
				return 1.5*x*x*x - 2.5*x*x + 1
			} else if x < 2 {
				return -.5*x*x*x + 2.5*x*x - 4*x + 2
			}
			return 0
		}
	case "lanczos":
		n = 6
		sinc := func(x float64) float64 {
			if math.Abs(x) < 1e-9 {
				return 1
			}
			return math.Sin(math.Pi*x) / (math.Pi * x)
		}
		f = func(x float64) float64 {
			if math.Abs(x) >= 3 {
				return 0
			}
			return sinc(x) * sinc(x/3)
		}
	case "nearest":
		f = func(x float64) float64 {
			if x > -.5 && x <= .5 {
				return 1
			}
			return 0
		}
	}
	k := kernel{n, make([]float32, 1025*n)}
	for p := 0; p <= 1024; p++ {
		t := float64(p) / 1024
		var s float64
		for i := 0; i < n; i++ {
			s += f(t - float64(i-n/2+1))
		}
		for i := 0; i < n; i++ {
			k.lut[p*n+i] = float32(f(t-float64(i-n/2+1)) / s)
		}
	}
	return k
}

func warpImage(src *Image, inv *Model, cv Canvas, kn kernel) (*Image, int, int) {
	o := newImage(cv.W, cv.H, len(src.P))
	o.Meta = src.Meta
	n := kn.n
	w, h := src.W, src.H
	var mu sync.Mutex
	ymin, ymax := cv.H, 0
	pfor(cv.H, func(ya, yb int) {
		xs, ys := make([]float64, cv.W/16+2), make([]float64, cv.W/16+2)
		var ix, iy [6]int
		for Y := ya; Y < yb; Y++ {
			for i := range xs {
				rx, ry := cv.toRef(float64(i*16), float64(Y))
				xs[i], ys[i] = inv.at(rx, ry)
			}
			any := false
			for X := 0; X < cv.W; X++ {
				g, f := X/16, float64(X%16)/16
				x, y := xs[g]*(1-f)+xs[g+1]*f, ys[g]*(1-f)+ys[g+1]*f
				di := Y*cv.W + X
				if x < 0 || y < 0 || x > float64(w-1) || y > float64(h-1) {
					for _, p := range o.P {
						p[di] = nan32
					}
					continue
				}
				any = true
				x0, y0 := int(x), int(y)
				kx := kn.lut[int((x-float64(x0))*1024+.5)*n:]
				ky := kn.lut[int((y-float64(y0))*1024+.5)*n:]
				for i := 0; i < n; i++ {
					ix[i] = clampi(x0+i-n/2+1, 0, w-1)
					iy[i] = clampi(y0+i-n/2+1, 0, h-1) * w
				}
				for c, p := range src.P {
					var s float32
					for j := 0; j < n; j++ {
						var r float32
						b := iy[j]
						for i := 0; i < n; i++ {
							r += p[b+ix[i]] * kx[i]
						}
						s += r * ky[j]
					}
					if n > 2 { // Ueberschwinger an Sternen begrenzen
						m := n/2 - 1
						q1, q2, q3, q4 := p[iy[m]+ix[m]], p[iy[m]+ix[m+1]], p[iy[m+1]+ix[m]], p[iy[m+1]+ix[m+1]]
						lo, hi := min(q1, q2, q3, q4), max(q1, q2, q3, q4)
						d := (hi - lo) * .4
						if u := lo - d*flanke(lo, hi); s < u {
							s = u
						} else if s > hi+d {
							s = hi + d
						}
					}
					o.P[c][di] = s
				}
			}
			if any {
				mu.Lock()
				ymin, ymax = min(ymin, Y), max(ymax, Y+1)
				mu.Unlock()
			}
		}
	})
	return o, ymin, ymax
}

func cellMedians(im *Image) (gw, gh int, T [][]float32) {
	gw, gh = (im.W+cellPx-1)/cellPx, (im.H+cellPx-1)/cellPx
	T = make([][]float32, len(im.P))
	for c := range T {
		T[c] = make([]float32, gw*gh)
	}
	pfor(gh, func(a, b int) {
		buf := make([]float32, 0, cellPx*cellPx)
		for gy := a; gy < b; gy++ {
			for gx := 0; gx < gw; gx++ {
				for c, p := range im.P {
					buf = buf[:0]
					tot := 0
					for y := gy * cellPx; y < min(im.H, (gy+1)*cellPx); y++ {
						for x := gx*cellPx + y%2; x < min(im.W, (gx+1)*cellPx); x += 2 {
							tot++
							if v := p[y*im.W+x]; v == v {
								buf = append(buf, v)
							}
						}
					}
					if len(buf) < 24 || len(buf) < tot*3/4 {
						T[c][gy*gw+gx] = nan32
					} else {
						T[c][gy*gw+gx] = median32(buf)
					}
				}
			}
		}
	})
	return
}

// pixNoise schaetzt das Rauschen aus Differenzen, unempfindlich gegen Nebel und Sterne
func pixNoise(p []float32, w, h int) float64 {
	var s []float32
	st := max(1, len(p)/400000)
	for i := 0; i < len(p)-3; i += st {
		if i%w > w-4 {
			continue
		}
		if d := p[i] - p[i+3]; d == d {
			s = append(s, float32(math.Abs(float64(d))))
		}
	}
	return 1.4826 * float64(median32(s)) / math.Sqrt2
}

func (a *App) prepSource(f *Frame) (*Image, error) {
	im, err := f.cal.load()
	if err != nil {
		return nil, fmt.Errorf("Zwischendatei fehlt: %w", err)
	}
	return debayer(im, a.Set.Debayer), nil
}

func (a *App) stepWarp(ctx context.Context, fs []*Frame, cv Canvas, tag string) error {
	kn := makeKernel(a.Set.Interp)
	done := 0
	a.live.neu(len(fs), "stapel")
	px := max(cv.W*cv.H, fs[0].cal.W*fs[0].cal.H)
	return each(ctx, len(fs), a.workers(px, float64(fs[0].cal.C*3+5)), func(i int) error {
		f := fs[i]
		src, err := a.prepSource(f)
		if err != nil {
			return err
		}
		o, y0, y1 := warpImage(src, f.match.Inv, cv, kn)
		w := &warped{y0: y0, y1: y1, scale: 1}
		w.gw, w.gh, w.T = cellMedians(o)
		for _, p := range o.P {
			w.noise = append(w.noise, pixNoise(p, o.W, o.H))
		}
		w.st, err = writeStore(a.tmpFile(fmt.Sprintf("r%s_%d.tmp", tag, f.ID)), o, f.cal.F32)
		if err != nil {
			return fmt.Errorf("Zwischenspeicher (Festplatte voll?): %w", err)
		}
		a.live.dazu(o, f.match.FluxR)
		// Randabstand fuer weiche Uebergaenge
		w.fea = make([]float32, w.gw*w.gh)
		fw := math.Max(a.Set.Feather/100*float64(min(f.cal.W, f.cal.H)), 1)
		for k := range w.fea {
			rx, ry := cv.toRef(float64(k%w.gw*cellPx+cellPx/2), float64(k/w.gw*cellPx+cellPx/2))
			x, y := f.match.Inv.at(rx, ry)
			d := math.Min(math.Min(x, float64(f.cal.W)-x), math.Min(y, float64(f.cal.H)-y))
			t := clampf(d/fw, .003, 1)
			w.fea[k] = float32(t * t * (3 - 2*t))
		}
		a.mu.Lock()
		f.warp = w
		done++
		d := done
		a.mu.Unlock()
		a.progress(float64(d)/float64(len(fs)), "Ausrichten: %d von %d", d, len(fs))
		return nil
	})
}

// ---------- Normalisierung ----------
// normalize gleicht Transparenz (Faktor) und Himmelshintergrund (Flaeche der Ordnung LNC) an.
func (a *App) normalize(fs []*Frame, ref *Frame) {
	gw, gh := fs[0].warp.gw, fs[0].warp.gh
	nc := len(fs[0].warp.T)
	for _, f := range fs {
		w := f.warp
		w.scale = 1
		w.off = make([][]float32, nc)
		for c := range w.off {
			w.off[c] = make([]float32, gw*gh)
		}
		if a.Set.Norm == "full" && f != ref && f.match.FluxR > 0 && f.NMatch >= 10 {
			w.scale = clampf(f.match.FluxR, .001, 1000)
			if s := w.neb * f.match.FluxR; w.neb > 0 && w.spread < .25 && s > .55 && s < 1.8 {
				w.scale = 1 / w.neb
			}
		}
	}
	if a.Set.Norm == "none" {
		return
	}
	for c := 0; c < nc; c++ {
		sum, cnt := make([]float64, gw*gh), make([]float64, gw*gh)
		addTo := func(f *Frame, sg float64) {
			for i, t := range f.warp.T[c] {
				if t == t {
					sum[i] += sg * (float64(t)*f.warp.scale + float64(f.warp.off[c][i]))
					cnt[i] += sg
				}
			}
		}
		fit := func(f *Frame, ord int) {
			type smp struct{ u, v, d float64 }
			var s []smp
			own := 0
			for i, t := range f.warp.T[c] {
				if t != t {
					continue
				}
				own++
				if cnt[i] > .5 {
					s = append(s, smp{float64(i%gw)/float64(gw)*2 - 1, float64(i/gw)/float64(gh)*2 - 1, sum[i]/cnt[i] - float64(t)*f.warp.scale})
				}
			}
			if len(s) < 4 {
				return
			}
			if float64(len(s)) < .5*float64(own) || len(s) < 40 {
				ord = min(ord, 1)
			}
			if float64(len(s)) < .25*float64(own) {
				ord = 0
			}
			co := []float64{}
			keep := s
			for it := 0; it < 3; it++ {
				if ord == 0 {
					var d []float64
					for _, q := range keep {
						d = append(d, q.d)
					}
					co = []float64{median64(d)}
					break
				}
				n := (ord + 1) * (ord + 2) / 2
				A, B, bs := mat(n), make([]float64, n), make([]float64, 16)
				for _, q := range keep {
					polyBasis(ord, q.u, q.v, bs)
					for i := 0; i < n; i++ {
						for j := 0; j < n; j++ {
							A[i][j] += bs[i] * bs[j]
						}
						B[i] += bs[i] * q.d
					}
				}
				for i := 1; i < n; i++ {
					A[i][i] += 1e-3 * float64(len(keep))
				}
				x, ok := solve(A, B)
				if !ok {
					return
				}
				co = x
				var rs []float64
				val := func(q smp) float64 {
					polyBasis(ord, q.u, q.v, bs)
					r := q.d
					for i := 0; i < n; i++ {
						r -= co[i] * bs[i]
					}
					return math.Abs(r)
				}
				for _, q := range keep {
					rs = append(rs, val(q))
				}
				lim := 4*median64(rs) + 1e-9
				var k2 []smp
				for _, q := range s {
					if val(q) < lim {
						k2 = append(k2, q)
					}
				}
				if len(k2) < n*3 {
					break
				}
				keep = k2
			}
			bs := make([]float64, 16)
			for i := range f.warp.off[c] {
				if len(co) == 1 {
					f.warp.off[c][i] = float32(co[0])
					continue
				}
				polyBasis(ord, float64(i%gw)/float64(gw)*2-1, float64(i/gw)/float64(gh)*2-1, bs)
				var r float64
				for j := range co {
					r += co[j] * bs[j]
				}
				f.warp.off[c][i] = float32(r)
			}
		}
		// erst nach und nach an die Referenz anschliessen (groesste Ueberlappung zuerst)
		addTo(ref, 1)
		left := []*Frame{}
		for _, f := range fs {
			if f != ref {
				left = append(left, f)
			}
		}
		// schon gut ueberdeckte Bilder gemeinsam anschliessen: O(n) statt O(n²)
		for len(left) > 0 {
			ov := make([]int, len(left))
			mx := 0
			for k, f := range left {
				for i, t := range f.warp.T[c] {
					if t == t && cnt[i] > .5 {
						ov[k]++
					}
				}
				mx = max(mx, ov[k])
			}
			var rest []*Frame
			var now []*Frame
			for k, f := range left {
				if ov[k]*10 >= mx*7 {
					now = append(now, f)
				} else {
					rest = append(rest, f)
				}
			}
			for _, f := range now {
				fit(f, 0)
			}
			for _, f := range now {
				addTo(f, 1)
			}
			left = rest
		}
		if len(fs) < 3 && a.Set.LNC == 0 {
			continue
		}
		it := a.Set.LNCIter
		if a.Set.LNC == 0 {
			it = 2
		}
		for k := 0; k < it; k++ {
			for _, f := range fs {
				if f == ref && a.Set.LNC == 0 {
					continue
				}
				addTo(f, -1)
				fit(f, a.Set.LNC)
				addTo(f, 1)
			}
		}
	}
}

func (a *App) frameWeight(f *Frame, c int) float64 {
	n := f.warp.noise[min(c, len(f.warp.noise)-1)] * f.warp.scale
	nw := 1 / math.Max(n*n, 1e-14)
	switch a.Set.Weight {
	case "noise":
		return nw
	case "fwhm":
		return 1 / math.Max(f.FWHM*f.FWHM, .25)
	case "stars":
		return float64(f.Stars) + 1
	case "quality":
		return nw / math.Max(f.FWHM, 1) * (1 - .5*f.Ecc*f.Ecc)
	}
	return 1
}

// ---------- Integration ----------
type stackOut struct {
	maps     *Image // Anteil dunkel/hell ausgeschlossen, Abdeckung
	im       *Image
	sig      [][]float32
	rejected float64
}

// satMark kennzeichnet ueberbelichtete Werte innerhalb eines Streifens
const satMark = 1000

func (a *App) integrate(ctx context.Context, fs []*Frame, cv Canvas, wantSig bool) (*stackOut, error) {
	nc := fs[0].warp.st.C
	out := &stackOut{im: newImage(cv.W, cv.H, nc)}
	if wantSig {
		for c := 0; c < nc; c++ {
			out.sig = append(out.sig, make([]float32, cv.W*cv.H))
		}
	}
	N := len(fs)
	if a.Set.Maps {
		out.maps = newImage(cv.W, cv.H, 3)
	}
	// waagerechte Stuetzstellen fuer die Kachelraster einmal vorberechnen
	gw := fs[0].warp.gw
	gx, gf := make([]int32, cv.W), make([]float32, cv.W)
	for x := range gx {
		q := clampf((float64(x)+.5)/cellPx-.5, 0, float64(gw-1))
		i := min(int(q), max(0, gw-2))
		gx[x], gf[x] = int32(i), float32(q-float64(i))
	}
	gridRow := func(g []float32, gh int, y int, dst []float32) (flat bool) {
		q := clampf((float64(y)+.5)/cellPx-.5, 0, float64(gh-1))
		i := min(int(q), max(0, gh-2))
		b := float32(q - float64(i))
		r0, r1 := g[i*gw:(i+1)*gw], g[min(i+1, gh-1)*gw:]
		flat = true
		for k := range r0 {
			dst[k] = r0[k]*(1-b) + r1[k]*b
			flat = flat && dst[k] == 1
		}
		dst[gw] = dst[gw-1]
		return
	}
	rows := clampi(int(a.Set.MemGB*.35e9/float64(N*cv.W*4)), 1, 512)
	bufs := make([][]float32, N)
	for i := range bufs {
		bufs[i] = make([]float32, rows*cv.W)
	}
	var rejN, totN int64
	var mu sync.Mutex
	for c := 0; c < nc; c++ {
		W := make([]float32, N)
		var ns []float64
		mw := 0.0
		for i, f := range fs {
			w := a.frameWeight(f, c)
			W[i] = float32(w)
			mw = math.Max(mw, w)
			ns = append(ns, f.warp.noise[c]*f.warp.scale)
		}
		for i := range fs {
			W[i] = float32(a.frameWeight(fs[i], c) / mw)
		}
		rj := rejector{mode: a.Set.Reject, lo: a.Set.KLow, hi: a.Set.KHigh, iter: a.Set.Iter, floor: median64(ns)}
		if a.Set.Combine == "max" || a.Set.Combine == "min" {
			rj.mode = "none"
		}
		for y := 0; y < cv.H; y += rows {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			n := min(rows, cv.H-y)
			act := []int{}
			for i, f := range fs {
				if f.warp.y1 > y && f.warp.y0 < y+n {
					act = append(act, i)
				}
			}
			if err := each(ctx, len(act), kerne(), func(j int) error {
				i := act[j]
				w := fs[i].warp
				f, e := os.Open(w.st.Path)
				if e != nil {
					return e
				}
				defer f.Close()
				b := bufs[i]
				if e := w.st.readRows(f, c, y, n, b); e != nil {
					return e
				}
				sc := float32(w.scale)
				sat := float32(math.Inf(1))
				if a.Set.HDR && fs[i].sat > 0 {
					sat = fs[i].sat
				}
				t := make([]float32, gw+1)
				for r := 0; r < n; r++ {
					gridRow(w.off[c], w.gh, y+r, t)
					row := b[r*cv.W : (r+1)*cv.W]
					for x, v := range row {
						if v == v {
							k := gx[x]
							row[x] = v*sc + t[k] + (t[k+1]-t[k])*gf[x]
							if v > sat {
								row[x] += satMark
							}
						}
					}
				}
				return nil
			}); err != nil {
				return nil, err
			}
			pfor(n, func(ra, rb int) {
				v, w, sc := make([]float32, N), make([]float32, N), make([]float32, N)
				var rr, tt int64
				fea, flat := make([][]float32, N), make([]bool, N)
				for _, j := range act {
					fea[j] = make([]float32, gw+1)
				}
				for r := ra; r < rb; r++ {
					if a.Set.Feather > 0 {
						for _, j := range act {
							flat[j] = gridRow(fs[j].warp.fea, fs[j].warp.gh, y+r, fea[j])
						}
					}
					for x := 0; x < cv.W; x++ {
						i := r*cv.W + x
						k := 0
						for _, j := range act {
							if q := bufs[j][i]; q == q {
								v[k] = q
								w[k] = W[j]
								if a.Set.Feather > 0 && !flat[j] {
									t, g := fea[j], gx[x]
									w[k] *= t[g] + (t[g+1]-t[g])*gf[x]
								}
								k++
							}
						}
						if a.Set.HDR && k > 0 {
							// ueberbelichtete Werte nur benutzen, wenn es nichts Besseres gibt
							m := 0
							for q := 0; q < k; q++ {
								if v[q] < satMark/2 {
									v[m], w[m] = v[q], w[q]
									m++
								}
							}
							// Ein ausgebrannter Kern muss auch im anderen Bild mindestens so hell wie die Saettigung sein.
							// Sonst fehlt der Stern dort (verwackelt, Wolke) und der Kern wuerde dunkel.
							if m > 0 && m < k {
								grenz := float32(math.Inf(1))
								for _, j := range act {
									if q := bufs[j][i]; q == q && q >= satMark/2 {
										grenz = min(grenz, q-satMark)
									}
								}
								mx := v[0]
								for _, q := range v[:m] {
									mx = max(mx, q)
								}
								if mx < grenz*.8 {
									// alle Werte wie ohne HDR benutzen
									k0 := 0
									for _, j := range act {
										if q := bufs[j][i]; q == q {
											if q >= satMark/2 {
												q -= satMark
											}
											v[k0], w[k0] = q, W[j]
											k0++
										}
									}
									m = k0
								}
							}
							if m > 0 {
								k = m
							} else {
								for q := 0; q < k; q++ {
									v[q] -= satMark
								}
							}
						}
						di := (y+r)*cv.W + x
						if k == 0 {
							out.im.P[c][di] = nan32
							continue
						}
						var res float32
						switch a.Set.Combine {
						case "max":
							res = slices.Max(v[:k])
						case "min":
							res = slices.Min(v[:k])
						default:
							lo, hi := rj.bounds(v[:k], sc)
							if a.Set.Combine == "median" {
								m := 0
								for _, q := range v[:k] {
									if q >= lo && q <= hi {
										sc[m] = q
										m++
									}
								}
								res = median32(sc[:m])
								rr += int64(k - m)
							} else {
								var s, sw float64
								for j := 0; j < k; j++ {
									if v[j] >= lo && v[j] <= hi {
										s += float64(v[j]) * float64(w[j])
										sw += float64(w[j])
									} else {
										rr++
									}
								}
								if sw > 0 {
									res = float32(s / sw)
								} else {
									copy(sc, v[:k])
									res = median32(sc[:k])
								}
							}
							tt += int64(k)
							if out.maps != nil {
								var lw, hg float32
								for _, q := range v[:k] {
									if q < lo {
										lw++
									} else if q > hi {
										hg++
									}
								}
								t := float32(N * nc)
								out.maps.P[0][di] += lw / t
								out.maps.P[1][di] += hg / t
								out.maps.P[2][di] += float32(k) / t
							}
							if out.sig != nil {
								var s float64
								m := 0
								for _, q := range v[:k] {
									if q >= lo && q <= hi {
										d := float64(q - res)
										s += d * d
										m++
									}
								}
								out.sig[c][di] = float32(math.Max(math.Sqrt(s/float64(max(1, m-1))), rj.floor*.7))
							}
						}
						out.im.P[c][di] = res
					}
				}
				mu.Lock()
				rejN += rr
				totN += tt
				mu.Unlock()
			})
			a.progress((float64(c)+float64(y+n)/float64(cv.H))/float64(nc), "Integrieren: Kanal %d von %d", c+1, nc)
		}
	}
	if totN > 0 {
		out.rejected = float64(rejN) / float64(totN) * 100
	}
	return out, nil
}

// drizzle verteilt jeden Originalpixel als verkleinertes Tropfenquadrat auf ein feineres Raster.
// Farbkameras werden dabei nicht interpoliert (Bayer-Drizzle).
func (a *App) drizzle(ctx context.Context, fs []*Frame, cv Canvas, base *stackOut, cb Canvas) (*Image, error) {
	nc := len(base.im.P)
	hoo := a.Set.Debayer == "hoo" && fs[0].cal.CFA != nil && nc == 3
	oiii := a.Set.Debayer == "oiii" && fs[0].cal.CFA != nil && nc == 1
	res := newImage(cv.W, cv.H, nc)
	for c := 0; c < nc; c++ {
		if hoo && c == 2 {
			copy(res.P[2], res.P[1])
			break
		}
		S, Wt := res.P[c], make([]float32, cv.W*cv.H)
		bp, bs := base.im.P[c], base.sig[c]
		// Frames nacheinander, Baender parallel: jedes Band schreibt nur eigene Zielzeilen
		for fi, f := range fs {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			im, err := f.cal.load()
			if err != nil {
				return nil, err
			}
			cfa := im.CFA
			if a.Set.Debayer == "aus" {
				cfa = nil
			}
			src := im.P[min(c, len(im.P)-1)]
			fw := float32(a.frameWeight(f, c) / a.frameWeight(fs[0], c))
			w := f.warp
			x0, y0 := f.toRef(float64(im.W)/2, float64(im.H)/2)
			x1, y1 := f.toRef(float64(im.W)/2+1, float64(im.H)/2)
			half := math.Hypot(x1-x0, y1-y0) * cv.S * a.Set.Pixfrac / 2
			const G = 16
			gw, gh := im.W/G+2, im.H/G+2
			gx, gy := make([]float64, gw*gh), make([]float64, gw*gh)
			for i := range gx {
				u, v := f.toRef(float64(i%gw*G), float64(i/gw*G))
				gx[i], gy[i] = (u-cv.X0+.5)*cv.S, (v-cv.Y0+.5)*cv.S // Kantenkoordinaten
			}
			K := kerne()
			var wg sync.WaitGroup
			for t := 0; t < K; t++ {
				wg.Add(1)
				go func(ya, yb int) {
					defer wg.Done()
					for sy := 0; sy < im.H; sy++ {
						g, q := sy/G, float64(sy%G)/G
						// Zeile ueberspringen, wenn sie das Band nicht beruehrt
						lo, hi := math.Inf(1), math.Inf(-1)
						for k := 0; k < gw; k++ {
							v := gy[g*gw+k]*(1-q) + gy[(g+1)*gw+k]*q
							lo, hi = math.Min(lo, v), math.Max(hi, v)
						}
						if hi+half < float64(ya) || lo-half > float64(yb) {
							continue
						}
						for sx := 0; sx < im.W; sx++ {
							if cfa != nil {
								cc := int(cfa.at(sx, sy))
								if oiii {
									if cc == 0 {
										continue
									}
								} else if cc != c && !(hoo && c == 1 && cc == 2) {
									continue
								}
							}
							h, p := sx/G, float64(sx%G)/G
							k := g*gw + h
							Y := (gy[k]*(1-p)+gy[k+1]*p)*(1-q) + (gy[k+gw]*(1-p)+gy[k+gw+1]*p)*q
							if Y+half <= float64(ya) || Y-half >= float64(yb) {
								continue
							}
							X := (gx[k]*(1-p)+gx[k+1]*p)*(1-q) + (gx[k+gw]*(1-p)+gx[k+gw+1]*p)*q
							if X-half < 0 || Y-half < 0 || X+half >= float64(cv.W) || Y+half >= float64(cv.H) {
								continue
							}
							v := src[sy*im.W+sx]
							if v != v {
								continue
							}
							// Position im Vorab-Stapel
							bx, by := X/cv.S*cb.S-.5, Y/cv.S*cb.S-.5
							v = v*float32(w.scale) + gridAt(w.off[c], w.gw, w.gh, (bx+.5)/cellPx-.5, (by+.5)/cellPx-.5)
							ix, iy := clampi(int(bx+.5), 1, cb.W-2), clampi(int(by+.5), 1, cb.H-2)
							b := iy*cb.W + ix
							m := bp[b]
							mn, mx := m, m
							for dy := -1; dy <= 1; dy++ {
								for dx := -1; dx <= 1; dx++ {
									u := bp[b+dy*cb.W+dx]
									if u < mn {
										mn = u
									}
									if u > mx {
										mx = u
									}
								}
							}
							if a.Set.Reject != "none" {
								s := bs[b]
								gr := (mx - mn) * .5
								if v < mn-gr-float32(a.Set.KLow)*s || v > mx+gr+float32(a.Set.KHigh)*s {
									continue
								}
							}
							wt := fw
							if a.Set.Feather > 0 {
								wt *= gridAt(w.fea, w.gw, w.gh, (bx+.5)/cellPx-.5, (by+.5)/cellPx-.5)
							}
							for oy := max(ya, int(Y-half)); oy <= int(Y+half) && oy < yb; oy++ {
								ay := math.Min(Y+half, float64(oy+1)) - math.Max(Y-half, float64(oy))
								if ay <= 0 {
									continue
								}
								for ox := int(X - half); ox <= int(X+half); ox++ {
									ax := math.Min(X+half, float64(ox+1)) - math.Max(X-half, float64(ox))
									if ax <= 0 {
										continue
									}
									z := float32(ax*ay) * wt
									S[oy*cv.W+ox] += z * v
									Wt[oy*cv.W+ox] += z
								}
							}
						}
					}
				}(cv.H*t/K, cv.H*(t+1)/K)
			}
			wg.Wait()
			a.progress((float64(c)+float64(fi+1)/float64(len(fs)))/float64(nc), "Drizzle: Kanal %d von %d, Bild %d von %d", c+1, nc, fi+1, len(fs))
		}
		holes := 0
		for i, z := range Wt {
			if z > 1e-6 {
				S[i] /= z
			} else {
				// Luecke aus dem Vorab-Stapel fuellen
				X, Y := float64(i%cv.W), float64(i/cv.W)
				bx, by := clampi(int((X+.5)/cv.S*cb.S), 0, cb.W-1), clampi(int((Y+.5)/cv.S*cb.S), 0, cb.H-1)
				S[i] = bp[by*cb.W+bx]
				holes++
			}
		}
		if h := float64(holes) / float64(len(Wt)); h > .1 && a.Set.Canvas != "union" {
			a.logf("warn", "Drizzle Kanal %d: %.0f%% der Pixel ohne eigene Daten. Mehr Bilder, größere Tropfen oder kleinere Skalierung helfen.", c+1, h*100)
		}
	}
	return res, nil
}

// transparency bestimmt aus den Sternhelligkeiten, wie klar der Himmel in jedem Bild war
func (a *App) transparency(fs []*Frame, ref *Frame) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var v []float64
	raw := func(f *Frame) float64 {
		if f == ref {
			return 1
		}
		if f.match.FluxR <= 0 || f.NMatch < 6 {
			return 0
		}
		t := 1 / f.match.FluxR
		if f.Exp > 0 && ref.Exp > 0 {
			t *= ref.Exp / f.Exp
		}
		if f.ISO > 0 && ref.ISO > 0 && f.ISO != ref.ISO {
			return 0 // andere Verstaerkung: nicht vergleichbar
		}
		return t
	}
	for _, f := range fs {
		f.Transp, f.Cloud = 0, false
		if t := raw(f); t > 0 {
			v = append(v, t)
		}
	}
	if len(v) < 2 {
		return
	}
	sort.Float64s(v)
	best := v[(len(v)-1)*8/10]
	for _, f := range fs {
		f.Transp = clampf(raw(f)/best*100, 0, 150)
	}
}

// extended misst flaechige Objekte (Nebel, Galaxien) gegen das Referenzbild. Anders als Sternfluesse haengt
// dieser Wert nicht von Schaerfe und Nachfuehrung ab.
func extended(f, ref *Frame) {
	f.warp.neb, f.warp.spread = 0, 0
	if f == ref || f.warp == nil || ref.warp == nil || len(f.warp.T) != len(ref.warp.T) {
		return
	}
	c := min(1, len(f.warp.T)-1)
	if len(f.warp.T) == 3 && finiteTop(ref.warp.T[0])/ref.warp.noise[0] > finiteTop(ref.warp.T[1])/ref.warp.noise[1] {
		c = 0
	}
	t, r := f.warp.T[c], ref.warp.T[c]
	mt, mr := finiteMedian(t), finiteMedian(r)
	var q []float64
	for i := range r {
		if s := float64(r[i]) - mr; s > 12*ref.warp.noise[c] && t[i] == t[i] {
			q = append(q, (float64(t[i])-mt)/s)
		}
	}
	if len(q) < 12 {
		return
	}
	m := median64(q)
	if m <= 0 {
		m = 1e-3
	}
	d := make([]float64, len(q))
	for i, v := range q {
		d[i] = math.Abs(v/m - 1)
	}
	f.warp.neb, f.warp.spread = m, 1.4826*median64(d)
}
func finiteTop(p []float32) float64 { return pct(p, .98) - finiteMedian(p) }

// dropClouds laesst truebe Bilder aus und solche, in denen der Nebel oertlich verdeckt ist
func (a *App) dropClouds(fs []*Frame, ref *Frame) []*Frame {
	if len(fs) < 4 || a.Set.RegMode == "none" {
		return fs
	}
	var out []*Frame
	n := 0
	for _, f := range fs {
		why := ""
		if f.Transp > 0 && f.Transp < 50 {
			why = fmt.Sprintf("nur %.0f %% Durchsicht", f.Transp)
		} else if m := f.warp.neb; f != ref && m > 0 {
			switch s := m * f.match.FluxR; {
			case f.warp.spread > .25:
				why = "Nebel teilweise verdeckt"
			case s < .55 || s > 1.8:
				why = "Sterne und Nebel verschieden stark verdeckt"
			}
		}
		if why != "" {
			n++
			a.mu.Lock()
			f.Cloud = true
			a.mu.Unlock()
			a.logf("warn", "Wolken: %s ausgelassen (%s)", filepath.Base(f.Path), why)
			continue
		}
		out = append(out, f)
	}
	if len(out) < 2 {
		a.logf("warn", "Fast alle Bilder sind trüb. Die Wolkenerkennung wird deshalb nicht angewendet.")
		for _, f := range fs {
			f.Cloud = false
		}
		return fs
	}
	if n > 0 {
		a.logf("info", "%d von %d Bildern wegen Wolken ausgelassen. Abschalten lässt sich das unter Registrieren.", n, len(fs))
	}
	return out
}
func finiteMedian(p []float32) float64 {
	m, _ := medMad(p, 1<<30)
	return m
}

func (a *App) stepIntegrate(ctx context.Context) error {
	var all []*Frame
	for _, f := range a.usable() {
		if f.match != nil && (f.Reg == "ok" || f.Reg == "ref") {
			all = append(all, f)
		}
	}
	if len(all) == 0 {
		return errors.New("Keine registrierten Lights vorhanden.")
	}
	defer func() { // registrierte Zwischenbilder belegen viel Platz
		g, _ := filepath.Glob(a.tmpFile("r*_*.tmp"))
		for _, p := range g {
			os.Remove(p)
		}
	}()
	if a.Set.OutDir != "" {
		if err := os.MkdirAll(a.Set.OutDir, 0o755); err != nil {
			return fmt.Errorf("Ausgabeordner nicht beschreibbar: %w", err)
		}
	}
	if err := a.cometShift(all); err != nil {
		return err
	}
	var ref *Frame
	for _, f := range all {
		if f.ID == a.refID {
			ref = f
		}
	}
	if ref == nil {
		return errors.New("Das Referenzbild fehlt, bitte neu registrieren.")
	}
	a.transparency(all, ref)
	scale := a.Set.Scale
	base := scale
	if a.Set.Drizzle {
		base = 1
	}
	cb, err := a.makeCanvas(all, ref, base)
	if err != nil {
		return err
	}
	cv := cb
	if a.Set.Drizzle {
		if cv, err = a.makeCanvas(all, ref, scale); err != nil {
			return err
		}
	}
	// Gruppen: je Filter und Farb/Mono ein Ergebnis auf derselben Leinwand
	groups := map[string][]*Frame{}
	for _, f := range all {
		nc := f.cal.C
		if f.cal.CFA != nil {
			nc = 3
			if a.Set.Debayer == "ha" || a.Set.Debayer == "oiii" {
				nc = 1
			}
		}
		k := fmt.Sprintf("%d|", nc)
		if a.Set.SplitFilter {
			k += f.Filter
		}
		if a.Set.SplitSess {
			k += fmt.Sprintf(" S%d", f.Session)
		}
		groups[k] = append(groups[k], f)
	}
	var ks []string
	for k := range groups {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	if len(ks) > 1 && a.Set.OutDir == "" {
		return errors.New("Bei mehreren Filtern bitte zuerst einen Ausgabeordner wählen, damit alle Ergebnisse gespeichert werden.")
	}
	stamp := time.Now().Format("2006-01-02_15-04-05")
	var first *Doc
	for _, k := range ks {
		fs := groups[k]
		r := fs[0]
		for _, f := range fs {
			if f == ref {
				r = f
			}
		}
		name := strings.TrimSpace(strings.SplitN(k, "|", 2)[1])
		if fs[0].cal.CFA != nil && name == "" {
			name = map[string]string{"ha": "Ha", "oiii": "OIII"}[a.Set.Debayer]
		}
		need := float64(len(fs)) * float64(cb.W) * float64(cb.H) * float64(k[0]-'0') * 2 / 1e9
		a.logf("info", "%s%d Lights, Bildfeld %d×%d, etwa %.1f GB Zwischenspeicher", pre(name), len(fs), cv.W, cv.H, need)
		if fr := frei(a.tmp); fr >= 0 && fr < need*1e9*1.1 {
			return fmt.Errorf("Für das Stapeln fehlen %.1f GB freier Platz auf dem Laufwerk mit %s. Nimm weniger Bilder oder schaffe Platz.", need*1.1-fr/1e9, a.tmp)
		}
		if err := a.stepWarp(ctx, fs, cb, "b"); err != nil {
			return err
		}
		for _, f := range fs {
			f.warp.neb, f.warp.spread = 0, 0
			if a.Set.RegMode == "stars" { // beim Kometen wandern Nebel durchs Bild, dort zaehlen nur die Sterne
				extended(f, r)
			}
		}
		if a.Set.Clouds {
			all := fs
			if fs = a.dropClouds(fs, r); len(fs) < len(all) {
				keep := map[*Frame]bool{}
				for _, f := range fs {
					keep[f] = true
				}
				for _, f := range all {
					if !keep[f] {
						os.Remove(f.warp.st.Path)
					}
				}
				if !keep[r] {
					r = fs[0]
				}
			}
		}
		a.progress(-1, "Normalisieren")
		if a.Set.RegMode == "none" && a.Set.Combine == "max" {
			for _, f := range fs { // Startrails: Helligkeiten unveraendert lassen
				f.warp.off = make([][]float32, len(f.warp.T))
				for c := range f.warp.off {
					f.warp.off[c] = make([]float32, f.warp.gw*f.warp.gh)
				}
			}
		} else {
			a.normalize(fs, r)
		}
		out, err := a.integrate(ctx, fs, cb, a.Set.Drizzle)
		if err != nil {
			return err
		}
		im := out.im
		if a.Set.Drizzle {
			if im, err = a.drizzle(ctx, fs, cv, out, cb); err != nil {
				return err
			}
		}
		if a.Set.RegMode == "stars" {
			if n := kerneReparieren(im, true); n > 0 {
				a.logf("warn", "%d Sterne hatten einen dunklen Kern und wurden repariert", n)
			}
		}
		im.Meta = Meta{Filter: name, Temp: math.NaN()}
		for _, f := range fs {
			im.Meta.Exp += f.Exp
		}
		a.logf("ok", "%sStapel fertig: %d Bilder, %s Gesamtbelichtung, %.1f%% der Werte ausgeschlossen", pre(name), len(fs), dur(im.Meta.Exp), out.rejected)
		d := newDoc(a, im, "Ergebnis"+strings.ReplaceAll(safeSuffix(name), "_", " "))
		if a.Set.OutDir != "" {
			p := filepath.Join(a.Set.OutDir, fmt.Sprintf("Stapel%s_%s.fits", safeSuffix(name), stamp))
			if len(ks) > 1 && name == "" {
				p = filepath.Join(a.Set.OutDir, fmt.Sprintf("Stapel_%s_%s.fits", map[byte]string{'1': "mono", '3': "farbe"}[k[0]], stamp))
			}
			if err := saveFITS(p, im, 32, map[string]string{"NCOMBINE": fmt.Sprint(len(fs))}); err != nil {
				return fmt.Errorf("Ergebnis konnte nicht gespeichert werden: %w", err)
			}
			a.logf("ok", "Gespeichert: %s", p)
			if out.maps != nil {
				mp := strings.TrimSuffix(p, ".fits") + "_Karten.fits"
				if err := saveFITS(mp, out.maps, 32, map[string]string{"KANAL1": "Anteil dunkel entfernt", "KANAL2": "Anteil hell entfernt", "KANAL3": "Abdeckung"}); err != nil {
					return err
				}
				a.logf("ok", "Karten gespeichert: %s", mp)
			}
			a.mu.Lock()
			a.Results = append(a.Results, Result{Path: p, Name: filepath.Base(p), W: im.W, H: im.H, C: len(im.P), N: len(fs)})
			a.mu.Unlock()
			d.Path = p
		}
		if first == nil || len(im.P) > len(first.im.P) {
			first = d
		}
		for _, f := range fs {
			os.Remove(f.warp.st.Path)
		}
	}
	a.setDoc(first)
	if u := ladeProgramme(); u.Auto {
		var ps []programm
		for _, p := range u.Programme {
			if p.An {
				ps = append(ps, p)
			}
		}
		if len(ps) > 0 {
			if err := a.uebergeben(ctx, first, ps, Stretch{Set: true, Auto: true, Strength: .2, Method: "mtf"}); err != nil {
				a.logf("fehler", "%v", err)
			}
		}
	}
	return nil
}
func pre(n string) string {
	if n == "" {
		return ""
	}
	return "Filter " + n + ": "
}
func dur(s float64) string {
	if s < 120 {
		return fmt.Sprintf("%.0f s", s)
	}
	if s < 7200 {
		return fmt.Sprintf("%.0f min", s/60)
	}
	return strings.Replace(fmt.Sprintf("%.1f h", s/3600), ".", ",", 1)
}
