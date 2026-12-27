// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"math"
	"sort"
)

type Star struct{ X, Y, Flux, FWHM, Ecc, Peak float64 }

type StarInfo struct {
	Stars                []Star
	FWHM, Ecc, BG, Noise float64
	Count                int
}

// bgMesh: Hintergrund/Rauschen je 64er-Kachel, robust gegen Sterne
func bgMesh(p []float32, w, h, cell int) (gw, gh int, med, sig []float32) {
	gw, gh = (w+cell-1)/cell, (h+cell-1)/cell
	med, sig = make([]float32, gw*gh), make([]float32, gw*gh)
	pfor(gh, func(a, b int) {
		buf := make([]float32, 0, cell*cell)
		for gy := a; gy < b; gy++ {
			for gx := 0; gx < gw; gx++ {
				buf = buf[:0]
				for y := gy * cell; y < min(h, gy*cell+cell); y += 2 {
					for x := gx * cell; x < min(w, gx*cell+cell); x++ {
						if v := p[y*w+x]; v == v {
							buf = append(buf, v)
						}
					}
				}
				if len(buf) < 16 {
					med[gy*gw+gx], sig[gy*gw+gx] = nan32, nan32
					continue
				}
				m := median32(buf)
				for i := range buf {
					buf[i] = float32(math.Abs(float64(buf[i] - m)))
				}
				med[gy*gw+gx], sig[gy*gw+gx] = m, 1.4826*median32(buf)
			}
		}
	})
	return
}

// gridAt: bilineare Interpolation auf Kachelmitten
func gridAt(g []float32, gw, gh int, fx, fy float64) float32 {
	fx = clampf(fx, 0, float64(gw-1))
	fy = clampf(fy, 0, float64(gh-1))
	x, y := min(int(fx), max(0, gw-2)), min(int(fy), max(0, gh-2))
	a, b := float32(fx-float64(x)), float32(fy-float64(y))
	x1, y1 := min(x+1, gw-1), min(y+1, gh-1)
	return (g[y*gw+x]*(1-a)+g[y*gw+x1]*a)*(1-b) + (g[y1*gw+x]*(1-a)+g[y1*gw+x1]*a)*b
}

func findStars(l []float32, w, h int, ksig float64, maxStars int) StarInfo {
	const cell = 64
	gw, gh, med, sig := bgMesh(l, w, h, cell)
	for i := range med {
		if isNaN(med[i]) {
			med[i], sig[i] = 0, 1e9
		}
	}
	info := StarInfo{}
	info.BG = float64(median32(append([]float32(nil), med...)))
	info.Noise = float64(median32(append([]float32(nil), sig...)))
	const R = 10
	found := make([][]Star, h/64+1)
	pfor(len(found), func(a, b int) {
		for band := a; band < b; band++ {
			for y := max(R, band*64); y < min(h-R, band*64+64); y++ {
				for x := R; x < w-R; x++ {
					i := y*w + x
					v := l[i]
					if !(v > l[i-1] && v >= l[i+1] && v > l[i-w] && v >= l[i+w] && v > l[i-w-1] && v >= l[i+w+1] && v > l[i-w+1] && v >= l[i+w-1]) {
						continue
					}
					fx, fy := (float64(x)+.5)/cell-.5, (float64(y)+.5)/cell-.5
					bg := gridAt(med, gw, gh, fx, fy)
					sg := gridAt(sig, gw, gh, fx, fy)
					if float64(v-bg) < ksig*float64(sg) || v-bg <= 0 {
						continue
					}
					// staerkstes Maximum im Umkreis 4
					ok := true
					for dy := -4; dy <= 4 && ok; dy++ {
						for dx := -4; dx <= 4; dx++ {
							if u := l[i+dy*w+dx]; u > v || u != u {
								ok = false
								break
							}
						}
					}
					if ok {
						if s, good := measure(l, w, x, y, float64(bg), float64(v-bg)); good {
							found[band] = append(found[band], s)
						}
					}
				}
			}
		}
	})
	var all []Star
	for _, f := range found {
		all = append(all, f...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Flux > all[j].Flux })
	info.Count = len(all)
	if len(all) > maxStars {
		all = all[:maxStars]
	}
	info.Stars = all
	var fw, ec []float64
	for _, s := range all[:min(len(all), 400)] {
		fw = append(fw, s.FWHM)
		ec = append(ec, s.Ecc)
	}
	info.FWHM, info.Ecc = median64(fw), median64(ec)
	return info
}

// measure: adaptive gaussgewichtete Momente (Schwerpunkt auf Bruchteile eines Pixels)
func measure(l []float32, w, x, y int, bg, peak float64) (Star, bool) {
	cx, cy, s2 := float64(x), float64(y), 2.5
	var sxx, syy, sxy float64
	const R = 10
	for it := 0; it < 12; it++ {
		var sw, mx, my, xx, yy, xy float64
		for dy := -R; dy <= R; dy++ {
			for dx := -R; dx <= R; dx++ {
				ax, ay := float64(x+dx)-cx, float64(y+dy)-cy
				r2 := ax*ax + ay*ay
				if r2 > 9*s2+4 || r2 > R*R {
					continue
				}
				v := (float64(l[(y+dy)*w+x+dx]) - bg) * math.Exp(-r2/(2*s2))
				if v != v {
					return Star{}, false
				}
				sw += v
				mx += v * ax
				my += v * ay
				xx += v * ax * ax
				yy += v * ay * ay
				xy += v * ax * ay
			}
		}
		if sw <= 0 {
			return Star{}, false
		}
		mx, my = mx/sw, my/sw
		xx, yy, xy = xx/sw-mx*mx, yy/sw-my*my, xy/sw-mx*my
		cx += 2 * mx
		cy += 2 * my
		if math.Abs(cx-float64(x)) > 2.5 || math.Abs(cy-float64(y)) > 2.5 {
			return Star{}, false
		}
		// Fensterwirkung herausrechnen
		d := xx*yy - xy*xy
		if d <= 1e-9 {
			return Star{}, false
		}
		ia, ib, ic := yy/d-1/s2, xx/d-1/s2, -xy/d
		D := ia*ib - ic*ic
		if D <= 1e-6 || ia <= 0 {
			s2 = math.Min(s2*1.6, 14)
			sxx, syy, sxy = 0, 0, 0
			continue
		}
		sxx, syy, sxy = ib/D, ia/D, -ic/D
		s2 = clampf((sxx+syy)/2, .5, 14)
	}
	if sxx <= 0 {
		return Star{}, false
	}
	t, q := (sxx+syy)/2, math.Sqrt(math.Pow((sxx-syy)/2, 2)+sxy*sxy)
	// Verbreiterung durch das 3x3-Filter (0.5 px² je Achse) abziehen
	a, b := t+q-.5, t-q-.5
	if b < .02 || a > 60 {
		return Star{}, false
	}
	if b < .12 && a < .25 { // schmaler als jede Optik: Hotpixel
		return Star{}, false
	}
	return Star{X: cx, Y: cy, Flux: peak * 2 * math.Pi * math.Sqrt((a+.5)*(b+.5)), FWHM: 2.3548 * math.Sqrt((a+b)/2),
		Ecc: math.Sqrt(math.Max(0, 1-b/a)), Peak: peak + bg}, true
}
