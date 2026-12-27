// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

// debayer: Verfahren "hq" (gradientenkorrigiert), "bilinear", "super" (halbe Auflösung nur intern gemittelt), "hoo" (Ha/OIII)
func debayer(im *Image, method string) *Image {
	if im.CFA == nil || len(im.P) != 1 {
		return im
	}
	if method == "aus" {
		n := *im
		n.CFA = nil
		return &n
	}
	w, h, s, cfa := im.W, im.H, im.P[0], im.CFA
	o := newImage(w, h, 3)
	o.Meta = im.Meta
	if w < 8 || h < 8 {
		return o
	}
	mir := func(v, n int) int { // Spiegelung erhaelt die Bayer-Paritaet
		if v < 0 {
			return -v
		}
		if v >= n {
			return 2*n - 2 - v
		}
		return v
	}
	if cfa.N == 6 {
		// X-Trans: abstandsgewichtete Interpolation im 5x5-Fenster
		type kv struct {
			dx, dy int
			g      float32
		}
		var tab [36][3][]kv
		for p := 0; p < 36; p++ {
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					c := cfa.at(p%6+dx+6, p/6+dy+6)
					d := dx*dx + dy*dy
					tab[p][c] = append(tab[p][c], kv{dx, dy, 1 / float32(d*d+1)})
				}
			}
		}
		pfor(h, func(a, b int) {
			for y := a; y < b; y++ {
				for x := 0; x < w; x++ {
					i := y*w + x
					t := &tab[(y%6)*6+x%6]
					own := cfa.at(x, y)
					for c := uint8(0); c < 3; c++ {
						if c == own {
							o.P[c][i] = s[i]
							continue
						}
						var sm, n float32
						for _, k := range t[c] {
							xx, yy := x+k.dx, y+k.dy
							if xx < 0 || yy < 0 || xx >= w || yy >= h {
								continue
							}
							sm += s[yy*w+xx] * k.g
							n += k.g
						}
						if n > 0 {
							o.P[c][i] = sm / n
						} else {
							o.P[c][i] = s[i]
						}
					}
				}
			}
		})
	} else {
		hq := method != "bilinear"
		pfor(h, func(a, b int) {
			for y := a; y < b; y++ {
				for x := 0; x < w; x++ {
					i := y*w + x
					var at func(dx, dy int) float32
					if x > 1 && y > 1 && x < w-2 && y < h-2 {
						at = func(dx, dy int) float32 { return s[i+dy*w+dx] }
					} else {
						at = func(dx, dy int) float32 { return s[mir(y+dy, h)*w+mir(x+dx, w)] }
					}
					v := s[i]
					c := cfa.at(x, y)
					n, so, we, ea := at(0, -1), at(0, 1), at(-1, 0), at(1, 0)
					if c == 1 {
						hc := cfa.at(x+1, y) // Farbe links/rechts
						vc := 2 - hc
						hv, vv := (we+ea)/2, (n+so)/2
						if hq {
							n2, s2, w2, e2 := at(0, -2), at(0, 2), at(-2, 0), at(2, 0)
							d := at(-1, -1) + at(1, -1) + at(-1, 1) + at(1, 1)
							gh := (5*v - w2 - e2 - d + (n2+s2)/2) / 8
							gv := (5*v - n2 - s2 - d + (w2+e2)/2) / 8
							hv = lim(hv+gh, we, ea, hv)
							vv = lim(vv+gv, n, so, vv)
						}
						o.P[1][i], o.P[hc][i], o.P[vc][i] = v, hv, vv
					} else {
						g := (n + so + we + ea) / 4
						d1, d2, d3, d4 := at(-1, -1), at(1, -1), at(-1, 1), at(1, 1)
						op := (d1 + d2 + d3 + d4) / 4
						if hq {
							far := at(0, -2) + at(0, 2) + at(-2, 0) + at(2, 0)
							lo, hi := min(n, so, we, ea), max(n, so, we, ea)
							g = min(max(g+(4*v-far)/8, lo), hi)
							lo, hi = min(d1, d2, d3, d4), max(d1, d2, d3, d4)
							op = min(max(op+(12*v-3*far)/16, lo), hi)
						}
						o.P[c][i], o.P[1][i], o.P[2-c][i] = v, g, op
					}
				}
			}
		})
	}
	if method == "ha" { // nur rote Pixel tragen Hα
		o.P = o.P[:1]
		return o
	}
	if method == "hoo" || method == "oiii" {
		g, b := o.P[1], o.P[2]
		pfor(w*h, func(a, e int) {
			for i := a; i < e; i++ {
				t := (g[i]*2 + b[i]) / 3
				g[i], b[i] = t, t
			}
		})
		if method == "oiii" {
			o.P = o.P[1:2]
		}
	}
	return o
}

// flanke: 1 in gleichmaessigen Bereichen, gegen 0 an steilen Sternflanken. Dort darf kein Wert unter seine
// Nachbarn fallen, sonst entstehen dunkle Punkte an Sternen.
func flanke(lo, hi float32) float32 {
	if hi <= 0 || lo <= 0 {
		return 0
	}
	t := lo / hi
	return t * t
}

func lim(v, a, b, m float32) float32 {
	lo, hi := min(a, b), max(a, b)
	// etwas Spielraum, da hier nur zwei Nachbarn bekannt sind
	d := (hi - lo) * .5
	return min(max(v, lo-d*flanke(lo, hi)), hi+d)
}

// luma: gleichgewichtete, leicht geglaettete Helligkeit (3x3-Binomial, neutral auf Bayer-Daten)
func luma(im *Image) []float32 {
	w, h := im.W, im.H
	src := im.P[0]
	if len(im.P) == 3 {
		src = make([]float32, w*h)
		pfor(w*h, func(a, b int) {
			for i := a; i < b; i++ {
				src[i] = (im.P[0][i] + im.P[1][i] + im.P[2][i]) / 3
			}
		})
	} else if im.CFA != nil && im.CFA.N == 6 {
		return luma(debayer(im, "bilinear"))
	}
	out := make([]float32, w*h)
	pfor(h, func(a, b int) {
		for y := a; y < b; y++ {
			u, d := y-1, y+1
			if u < 0 {
				u = d
			}
			if d >= h {
				d = u
			}
			p, q, r := src[u*w:u*w+w], src[y*w:y*w+w], src[d*w:d*w+w]
			for x := 0; x < w; x++ {
				l, k := x-1, x+1
				if l < 0 {
					l = k
				}
				if k >= w {
					k = l
				}
				out[y*w+x] = (p[l] + p[k] + r[l] + r[k] + 2*(p[x]+r[x]+q[l]+q[k]) + 4*q[x]) / 16
			}
		}
	})
	return out
}
