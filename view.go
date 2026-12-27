// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"errors"
	"image"
	"math"
	"sync"
)

// Stretch: Anzeigeeinstellungen; beim Export "wie angezeigt" gelten dieselben Werte
type Stretch struct {
	Set      bool
	Auto     bool    // aus = linear
	Strength float64 // Zielhelligkeit des Himmels 0.05..0.5
	Black    float64 // Schwarzpunkt in sigma unter dem Himmel
	Sat      float64
	Contrast float64
	Linked   bool
	Method   string // mtf|farbe|asinh
	floor    float64
}
type stretchP struct {
	c0, m    [3]float32
	auto     bool
	sat, con float32
	n        int
	mode     int     // 0 je Kanal, 1 Farbe erhalten, 2 asinh
	as       float32 // asinh-Staerke
	c1, m1   float32
}

func mtf(m, x float32) float32 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return (m - 1) * x / ((2*m-1)*x - m)
}
func (v Stretch) params(im *Image) *stretchP {
	if v.Strength == 0 {
		v.Strength = .2
	}
	p := &stretchP{auto: v.Auto, sat: float32(v.Sat), con: float32(v.Contrast), n: len(im.P)}
	if !v.Auto {
		return p
	}
	var c0, md [3]float64
	for c := range im.P {
		m, s := medMad(im.P[c], 300000)
		s = math.Max(s, math.Max(v.floor, 1e-7))
		c0[c] = m - (2.8-v.Black)*s
		md[c] = m - c0[c]
	}
	if len(im.P) == 3 && v.Linked {
		a, b := (c0[0]+c0[1]+c0[2])/3, (md[0]+md[1]+md[2])/3
		for c := range c0 {
			c0[c], md[c] = a, b
		}
	}
	t := float32(clampf(v.Strength, .02, .6))
	for c := range im.P {
		p.c0[c] = float32(c0[c])
		x := float32(clampf(md[c]/(1-c0[c]), 1e-7, .999))
		p.m[c] = mtf(t, x) // Mitteltonwert, der x auf t abbildet
	}
	if v.Method == "farbe" || v.Method == "asinh" {
		// gemeinsame Kurve auf der Helligkeit: Sternfarben bleiben erhalten
		p.mode = 1
		var md1, sg float64
		for c := range im.P {
			md1 += md[c] / float64(len(im.P))
			_, s := medMad(im.P[c], 300000)
			sg += s / float64(len(im.P))
		}
		// jeden Kanal auf denselben Himmelswert bringen
		for c := range im.P {
			p.c0[c] = float32(c0[c] + md[c] - md1)
		}
		p.m1 = mtf(t, float32(clampf(md1, 1e-7, .999)))
		if v.Method == "asinh" {
			p.mode = 2
			lo, hi := 1e-3, 1e8
			for i := 0; i < 80; i++ {
				q := math.Sqrt(lo * hi)
				if math.Asinh(q*md1)/math.Asinh(q) < float64(t) {
					lo = q
				} else {
					hi = q
				}
			}
			p.as = float32(lo)
		}
	}
	return p
}
func (s *stretchP) apply(p []float32) {
	if s.auto && s.mode > 0 {
		var l float32
		for c := range p {
			p[c] -= s.c0[c]
			l += p[c]
		}
		l /= float32(len(p))
		var g float32
		if l > 1e-9 {
			if s.mode == 2 {
				g = float32(math.Asinh(float64(s.as*l))/math.Asinh(float64(s.as))) / l
			} else {
				g = mtf(s.m1, l) / l
			}
		}
		var mx float32
		for c := range p {
			p[c] = max(p[c]*g, 0)
			mx = max(mx, p[c])
		}
		if mx > .7 { // Schulter statt hartem Anschlag: helle Bereiche behalten Farbe und Zeichnung
			g := (.7 + .3*(1-float32(math.Exp(-float64(mx-.7)/.3)))) / mx
			t := min(max(mx-1, 0)*.12, .8)
			for c := range p {
				p[c] = p[c]*g*(1-t) + t
			}
		}
	} else if s.auto {
		for c := range p {
			p[c] = mtf(s.m[c], (p[c]-s.c0[c])/(1-s.c0[c]))
		}
	}
	if s.sat != 0 && len(p) == 3 {
		l := (p[0] + p[1] + p[2]) / 3
		for c := range p {
			p[c] = l + (p[c]-l)*(1+s.sat)
		}
	}
	if s.con != 0 {
		for c := range p {
			x := min(max(p[c], 0), 1)
			q := x * x * (3 - 2*x)
			p[c] = x + (q-x)*s.con
		}
	}
	for c := range p {
		p[c] = min(max(p[c], 0), 1)
	}
}

// viewCache haelt das zuletzt gezeigte Bild mit verkleinerten Stufen
type viewCache struct {
	mu   sync.Mutex
	key  string
	pyr  []*Image
	spk  string
	sp   *stretchP
	info string
	alt  viewSlot
	mini map[string]*miniIm
}
type viewSlot struct {
	key string
	pyr []*Image
	spk string
	sp  *stretchP
}
type miniIm struct {
	im *Image
	k  float64
	sp *stretchP
	w  int
	h  int
}

// blink liefert ein verkleinertes Einzelbild; die letzten 40 bleiben im Speicher
func (v *viewCache) blink(key string, st Stretch, load func() (*Image, error)) (*miniIm, error) {
	if m := v.mini[key]; m != nil {
		return m, nil
	}
	im, err := load()
	if err != nil {
		return nil, err
	}
	m := &miniIm{k: 1, sp: st.params(im), w: im.W, h: im.H}
	for im.W > 1300 {
		im = half(im)
		m.k *= 2
	}
	m.im = im
	if v.mini == nil || len(v.mini) > 40 {
		v.mini = map[string]*miniIm{}
	}
	v.mini[key] = m
	return m, nil
}

// renderBlink zeichnet das Einzelbild im Raster der Referenz, falls es registriert ist
func (m *miniIm) render(cx, cy, zoom float64, ww, wh int, inv *Model) *image.RGBA {
	o := image.NewRGBA(image.Rect(0, 0, ww, wh))
	pfor(wh, func(a, b int) {
		p := make([]float32, len(m.im.P))
		for Y := a; Y < b; Y++ {
			for X := 0; X < ww; X++ {
				q := o.Pix[(Y*ww+X)*4:]
				q[0], q[1], q[2], q[3] = 11, 13, 18, 255
				x, y := (float64(X)+.5-float64(ww)/2)/zoom+cx, (float64(Y)+.5-float64(wh)/2)/zoom+cy
				if inv != nil {
					x, y = inv.at(x-.5, y-.5)
					x, y = x+.5, y+.5
				}
				x, y = x/m.k, y/m.k
				if x < 0 || y < 0 || x >= float64(m.im.W) || y >= float64(m.im.H) {
					continue
				}
				i := int(y)*m.im.W + int(x)
				bad := false
				for c := range p {
					p[c] = m.im.P[c][i]
					bad = bad || p[c] != p[c]
				}
				if bad {
					continue
				}
				m.sp.apply(p)
				for c := 0; c < 3; c++ {
					q[c] = uint8(p[min(c, len(p)-1)]*255 + .5)
				}
			}
		}
	})
	return o
}

func half(im *Image) *Image {
	o := newImage(max(1, im.W/2), max(1, im.H/2), len(im.P))
	pfor(o.H, func(a, b int) {
		for y := a; y < b; y++ {
			for x := 0; x < o.W; x++ {
				for c, p := range im.P {
					i := min(2*y, im.H-1)*im.W + min(2*x, im.W-1)
					j, k := i, 0
					if 2*x+1 < im.W {
						k = 1
					}
					if 2*y+1 < im.H {
						j = i + im.W
					}
					var s, n float32
					for _, v := range [4]float32{p[i], p[i+k], p[j], p[j+k]} {
						if v == v {
							s += v
							n++
						}
					}
					if n > 0 {
						o.P[c][y*o.W+x] = s / n
					} else {
						o.P[c][y*o.W+x] = nan32
					}
				}
			}
		}
	})
	return o
}

func (v *viewCache) get(key string, load func() (*Image, error)) error {
	if v.key == key {
		return nil
	}
	// das zuvor gezeigte Bild behalten: schneller Vorher-Nachher-Vergleich
	old := viewSlot{v.key, v.pyr, v.spk, v.sp}
	if v.alt.key == key {
		v.key, v.pyr, v.spk, v.sp = v.alt.key, v.alt.pyr, v.alt.spk, v.alt.sp
		v.alt = old
		return nil
	}
	v.alt = viewSlot{}
	im, err := load()
	if err != nil {
		v.alt = old
		return err
	}
	v.alt = old
	v.pyr = []*Image{im}
	for im.W > 500 && im.H > 500 {
		im = half(im)
		v.pyr = append(v.pyr, im)
	}
	v.key, v.spk = key, ""
	return nil
}

// render zeichnet den Ausschnitt mit Mittelpunkt cx,cy (Bildpixel) in ww×wh Bildschirmpunkten
func (v *viewCache) render(cx, cy, zoom float64, ww, wh int, st Stretch, spk string) (*image.RGBA, error) {
	if len(v.pyr) == 0 {
		return nil, errors.New("kein Bild")
	}
	full := v.pyr[0]
	if v.spk != spk {
		v.sp, v.spk = st.params(full), spk
	}
	lv := 0
	z := zoom
	for lv < len(v.pyr)-1 && z <= .5 {
		lv++
		z *= 2
	}
	im := v.pyr[lv]
	k := float64(int(1) << lv)
	o := image.NewRGBA(image.Rect(0, 0, ww, wh))
	sp := v.sp
	pfor(wh, func(a, b int) {
		p := make([]float32, len(im.P))
		for Y := a; Y < b; Y++ {
			sy := ((float64(Y)+.5-float64(wh)/2)/zoom + cy) / k
			for X := 0; X < ww; X++ {
				q := o.Pix[(Y*ww+X)*4:]
				q[3] = 255
				q[0], q[1], q[2] = 11, 13, 18
				sx := ((float64(X)+.5-float64(ww)/2)/zoom + cx) / k
				if sx < 0 || sy < 0 || sx >= float64(im.W) || sy >= float64(im.H) {
					continue
				}
				ok := true
				if z >= 1 { // Pixel zeigen, wie sie sind
					i := int(sy)*im.W + int(sx)
					for c := range p {
						p[c] = im.P[c][i]
					}
				} else {
					fx, fy := math.Max(sx-.5, 0), math.Max(sy-.5, 0)
					x0, y0 := int(fx), int(fy)
					x1, y1 := min(x0+1, im.W-1), min(y0+1, im.H-1)
					u, w := float32(fx-float64(x0)), float32(fy-float64(y0))
					for c, s := range im.P {
						p[c] = (s[y0*im.W+x0]*(1-u)+s[y0*im.W+x1]*u)*(1-w) + (s[y1*im.W+x0]*(1-u)+s[y1*im.W+x1]*u)*w
					}
				}
				for _, t := range p {
					if t != t {
						ok = false
					}
				}
				if !ok {
					q[0], q[1], q[2] = 20, 23, 30
					continue
				}
				sp.apply(p)
				for c := 0; c < 3; c++ {
					q[c] = uint8(p[min(c, len(p)-1)]*255 + .5)
				}
			}
		}
	})
	return o, nil
}

func (v *viewCache) hist() [][]int {
	if len(v.pyr) == 0 || v.sp == nil {
		return nil
	}
	im := v.pyr[min(1, len(v.pyr)-1)]
	h := make([][]int, len(im.P))
	for c := range h {
		h[c] = make([]int, 128)
	}
	p := make([]float32, len(im.P))
	for i := 0; i < im.W*im.H; i += im.W*im.H/300000 + 1 {
		ok := true
		for c := range p {
			p[c] = im.P[c][i]
			ok = ok && p[c] == p[c]
		}
		if !ok {
			continue
		}
		v.sp.apply(p)
		for c := range p {
			h[c][int(p[c]*127)]++
		}
	}
	return h
}
