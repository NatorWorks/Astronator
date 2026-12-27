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
)

// Doc: das gerade bearbeitete Bild mit Rueckgaengig-Verlauf auf der Platte
type Doc struct {
	im     *Image
	Name   string
	Path   string
	Linear bool
	hist   []histE
	redo   []histE
	rev    int64
}
type histE struct {
	st     *Store
	name   string
	linear bool
	meta   Meta
}

var docSeq int64

func newDoc(a *App, im *Image, name string) *Doc {
	docSeq++
	return &Doc{im: im, Name: name, Linear: true, rev: docSeq}
}
func (a *App) setDoc(d *Doc) {
	a.mu.Lock()
	if a.doc != nil {
		for _, h := range append(a.doc.hist, a.doc.redo...) {
			os.Remove(h.st.Path)
		}
	}
	a.doc = d
	a.notify()
	a.mu.Unlock()
}
func (a *App) snap(d *Doc, name string) (histE, error) {
	docSeq++
	st, err := writeStore(a.tmpFile(fmt.Sprintf("u_%d.tmp", docSeq)), d.im, true)
	return histE{st, name, d.Linear, d.im.Meta}, err
}

type Args struct {
	Op       string
	N        map[string]float64
	S        map[string]string
	Rects    [][4]float64
	Punkte   [][2]float64
	Files    []string
	View     Stretch
	Channels []string
	Weights  []float64
}

func (g Args) f(k string, d float64) float64 {
	if v, ok := g.N[k]; ok && v == v {
		return v
	}
	return d
}

var toolNames = map[string]string{"bg": "Hintergrund entfernen", "neutral": "Hintergrund neutralisieren", "starcolor": "Sternfarben kalibrieren",
	"scnr": "Grünstich entfernen", "hsl": "Farbbereich ändern", "stretch": "Strecken", "denoise": "Entrauschen", "sharpen": "Schärfen",
	"deconv": "Dekonvolution", "stars": "Sterne verkleinern", "crop": "Zuschneiden", "rotate": "Drehen", "flip": "Spiegeln", "resize": "Größe ändern",
	"banding": "Streifen entfernen", "local": "Lokaler Kontrast", "levels": "Tonwerte", "blend": "Bild einrechnen",
	"kirausch": "KI-Entrauschen", "kischarf": "KI-Schärfen", "kisterne": "KI-Sterntrennung", "kiauto": "KI-Automatik", "kerne": "Sternkerne reparieren"}

func (a *App) applyTool(ctx context.Context, g Args) error {
	a.mu.Lock()
	d := a.doc
	a.mu.Unlock()
	if d == nil {
		return errors.New("Kein Bild geöffnet.")
	}
	nm := toolNames[g.Op]
	if g.Op == "bg" && g.S["zeigen"] == "1" {
		nm = "Hintergrundmodell"
	}
	if nm == "" {
		return errors.New("Unbekanntes Werkzeug")
	}
	a.progress(-1, "%s", nm)
	h, err := a.snap(d, nm)
	if err != nil {
		return fmt.Errorf("Zwischenspeicher: %w", err)
	}
	im, lin, err := runTool(ctx, a, d.im.clone(), g, d.Linear)
	if err == nil && im != nil {
		switch g.Op {
		case "sharpen", "deconv":
			nichtDunkler(d.im, im, clampi(int(math.Ceil(g.f("radius", 2))), 2, 6))
		}
		switch g.Op {
		case "kirausch", "kischarf", "kiauto", "deconv", "sharpen", "stars", "local", "denoise", "kisterne":
			if g.S["mode"] != "nur" && g.S["mode"] != "weg" && g.S["remove"] != "1" && g.S["remove"] != "2" {
				if n := kernSchutz(d.im, im); n > 0 {
					a.logf("info", "%d Sternkerne vor dunklen Löchern geschützt", n)
				}
			}
		}
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		os.Remove(h.st.Path)
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range d.redo {
		os.Remove(r.st.Path)
	}
	d.redo = nil
	d.hist = append(d.hist, h)
	if len(d.hist) > 15 {
		os.Remove(d.hist[0].st.Path)
		d.hist = d.hist[1:]
	}
	docSeq++
	d.im, d.Linear, d.rev = im, lin, docSeq
	a.notify()
	return nil
}

func (a *App) undo(redo bool) error {
	a.mu.Lock()
	d := a.doc
	a.mu.Unlock()
	if d == nil {
		return nil
	}
	from, to := &d.hist, &d.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return nil
	}
	e := (*from)[len(*from)-1]
	im, err := e.st.load()
	if err != nil {
		return err
	}
	im.Meta = e.meta
	s, err := a.snap(d, e.name)
	if err != nil {
		return err
	}
	a.mu.Lock()
	*from = (*from)[:len(*from)-1]
	*to = append(*to, s)
	os.Remove(e.st.Path)
	docSeq++
	d.im, d.Linear, d.rev = im, e.linear, docSeq
	a.notify()
	a.mu.Unlock()
	return nil
}

func runTool(ctx context.Context, a *App, im *Image, g Args, lin bool) (*Image, bool, error) {
	need3 := func() error {
		if len(im.P) != 3 {
			return errors.New("Dieses Werkzeug braucht ein Farbbild.")
		}
		return nil
	}
	switch g.Op {
	case "bg":
		return im, lin, hintergrund(a, im, g)
	case "neutral":
		if e := need3(); e != nil {
			return nil, lin, e
		}
		neutralize(im)
	case "starcolor":
		if e := need3(); e != nil {
			return nil, lin, e
		}
		k, n, err := starColor(im)
		if err != nil {
			return nil, lin, err
		}
		a.logf("ok", "Sternfarben aus %d Sternen: Rot ×%.3f, Grün ×%.3f, Blau ×%.3f", n, k[0], k[1], k[2])
	case "scnr":
		if e := need3(); e != nil {
			return nil, lin, e
		}
		s := float32(g.f("amount", .8))
		// Bezug ist der Himmelshintergrund, damit lineare Bilder keinen Farbstich bekommen
		var bg [3]float32
		for c := range bg {
			m, _ := medMad(im.P[c], 200000)
			bg[c] = float32(m)
		}
		eachPx(im, func(p []float32) {
			t := (p[0]-bg[0]+p[2]-bg[2])/2 + bg[1]
			if p[1] > t {
				p[1] += (t - p[1]) * s
			}
		})
	case "hsl":
		if e := need3(); e != nil {
			return nil, lin, e
		}
		hsl(im, g.f("hue", 0), g.f("width", 60), g.f("shift", 0), g.f("sat", 0), g.f("lum", 0))
	case "stretch":
		v := g.View
		v.Auto = v.Auto || !v.Set
		sp := v.params(im)
		eachPx(im, func(p []float32) { sp.apply(p) })
		return im, false, nil
	case "denoise":
		denoise(im, g.f("amount", 1), g.f("color", 1.5), clampi(int(g.f("levels", 4)), 1, 6))
	case "sharpen":
		sharpen(im, g.f("radius", 1.5), g.f("amount", .8), lin)
	case "deconv":
		l := luma(im)
		in := findStars(l, im.W, im.H, 15, 300)
		fw := g.f("fwhm", 0)
		if fw <= 0 {
			fw = in.FWHM
		}
		if fw <= 0 {
			return nil, lin, errors.New("Es wurden keine Sterne zum Messen der Unschärfe gefunden. Gib den Sterndurchmesser (FWHM) selbst an.")
		}
		a.logf("info", "Dekonvolution mit FWHM %.2f Pixel", fw)
		return im, lin, deconv(ctx, im, fw/2.3548, clampi(int(g.f("iter", 15)), 1, 100))
	case "stars":
		reduceStars(im, g.f("amount", .5), clampi(int(g.f("radius", 2)), 1, 12), g.S["remove"])
	case "kirausch":
		return im, lin, kiDenoise(ctx, a, im, lin, clampf(g.f("amount", .9), 0, 1), clampf(g.f("color", 1), 0, 1), 0, 1)
	case "kischarf":
		return im, lin, kiSharpen(ctx, a, im, lin, g.S["ziel"], clampf(g.f("amount", .8), 0, 1.5), 0, 1)
	case "kisterne":
		return im, lin, kiStars(ctx, a, im, lin, g.S["mode"], clampf(g.f("amount", .5), 0, 1), 0, 1)
	case "kerne":
		n := kerneReparieren(im, lin)
		if n == 0 {
			return nil, lin, errors.New("Keine dunklen Sternkerne gefunden.")
		}
		a.logf("ok", "%d dunkle Sternkerne repariert", n)
	case "kiauto":
		return kiAuto(ctx, a, im, lin, g)
	case "banding":
		banding(im, g.f("amount", 1), g.S["dir"] == "v")
	case "local":
		localContrast(im, g.f("amount", .5), g.f("core", 0), g.f("size", 4))
	case "levels":
		b, w, m := float32(g.f("black", 0)), float32(g.f("white", 1)), g.f("mid", 1)
		if w <= b+.01 {
			return nil, lin, errors.New("Weiß muss heller als Schwarz sein.")
		}
		eachPx(im, func(p []float32) {
			for c := range p {
				x := min(max((p[c]-b)/(w-b), 0), 1)
				p[c] = float32(math.Pow(float64(x), 1/m))
			}
		})
	case "blend":
		return im, lin, a.blend(im, g)
	case "crop":
		if len(g.Rects) == 0 {
			return nil, lin, errors.New("Ziehe zuerst einen Rahmen im Bild auf.")
		}
		r := g.Rects[len(g.Rects)-1]
		x0, y0 := clampi(int(math.Min(r[0], r[2])), 0, im.W-1), clampi(int(math.Min(r[1], r[3])), 0, im.H-1)
		x1, y1 := clampi(int(math.Max(r[0], r[2]))+1, 1, im.W), clampi(int(math.Max(r[1], r[3]))+1, 1, im.H)
		if x1-x0 < 16 || y1-y0 < 16 {
			return nil, lin, errors.New("Der Ausschnitt ist zu klein.")
		}
		return crop(im, x0, y0, x1, y1), lin, nil
	case "rotate":
		return rotate(im, g.f("angle", 90)), lin, nil
	case "flip":
		h := g.S["dir"] != "v"
		for _, p := range im.P {
			if h {
				for y := 0; y < im.H; y++ {
					slices.Reverse(p[y*im.W : (y+1)*im.W])
				}
			} else {
				for y := 0; y < im.H/2; y++ {
					a, b := p[y*im.W:(y+1)*im.W], p[(im.H-1-y)*im.W:(im.H-y)*im.W]
					for x := range a {
						a[x], b[x] = b[x], a[x]
					}
				}
			}
		}
	case "resize":
		return resize(im, clampf(g.f("scale", .5), .05, 3)), lin, nil
	}
	return im, lin, nil
}

// eachPx ruft f mit den Kanalwerten jedes gueltigen Pixels auf
func eachPx(im *Image, f func(p []float32)) {
	pfor(im.H, func(a, b int) {
		v := make([]float32, len(im.P))
		for i := a * im.W; i < b*im.W; i++ {
			ok := true
			for c := range v {
				v[c] = im.P[c][i]
				if v[c] != v[c] {
					ok = false
				}
			}
			if ok {
				f(v)
				for c := range v {
					im.P[c][i] = v[c]
				}
			}
		}
	})
}

func removeBG(im *Image, ord int, tol float64, div bool, ex [][4]float64, rbf bool) error {
	cell := max(16, min(im.W, im.H)/40)
	gw, gh := im.W/cell, im.H/cell
	for c, p := range im.P {
		type smp struct{ u, v, z float64 }
		var s []smp
		buf := make([]float32, 0, cell*cell)
		for gy := 0; gy < gh; gy++ {
		next:
			for gx := 0; gx < gw; gx++ {
				cx, cy := (float64(gx)+.5)*float64(cell), (float64(gy)+.5)*float64(cell)
				for _, r := range ex {
					if cx > math.Min(r[0], r[2]) && cx < math.Max(r[0], r[2]) && cy > math.Min(r[1], r[3]) && cy < math.Max(r[1], r[3]) {
						continue next
					}
				}
				buf = buf[:0]
				for y := gy * cell; y < (gy+1)*cell; y++ {
					for x := gx * cell; x < (gx+1)*cell; x++ {
						if v := p[y*im.W+x]; v == v {
							buf = append(buf, v)
						}
					}
				}
				if len(buf) > cell*cell/2 {
					s = append(s, smp{cx/float64(im.W)*2 - 1, cy/float64(im.H)*2 - 1, float64(median32(buf))})
				}
			}
		}
		n := (ord + 1) * (ord + 2) / 2
		if len(s) < n*2 {
			return errors.New("Zu wenig freier Hintergrund. Verkleinere die ausgeschlossenen Bereiche.")
		}
		bs := make([]float64, 16)
		var co []float64
		eval := func(u, v float64, bs []float64) float64 {
			polyBasis(ord, u, v, bs)
			var r float64
			for i := range co {
				r += co[i] * bs[i]
			}
			return r
		}
		keep := s
		for it := 0; it < 12; it++ {
			A, B := mat(n), make([]float64, n)
			for _, q := range keep {
				polyBasis(ord, q.u, q.v, bs)
				for i := 0; i < n; i++ {
					for j := 0; j < n; j++ {
						A[i][j] += bs[i] * bs[j]
					}
					B[i] += bs[i] * q.z
				}
			}
			for i := range A {
				A[i][i] += 1e-6 * float64(len(keep))
			}
			x, ok := solve(A, B)
			if !ok {
				return errors.New("Hintergrundmodell konnte nicht berechnet werden.")
			}
			co = x
			var r []float64
			for _, q := range keep {
				r = append(r, q.z-eval(q.u, q.v, bs))
			}
			md := median64(r)
			ab := make([]float64, len(r))
			for i := range r {
				ab[i] = math.Abs(r[i] - md)
			}
			sd := 1.4826*median64(ab) + 1e-9
			var k2 []smp
			for _, q := range s { // Nebel ist heller: oben strenger als unten
				if d := q.z - eval(q.u, q.v, bs) - md; d < tol*sd && d > -2*tol*sd {
					k2 = append(k2, q)
				}
			}
			if len(k2) < n*2 || len(k2) < len(s)/10 || len(k2) == len(keep) && it > 0 {
				break
			}
			keep = k2
		}
		var z []float64
		for _, q := range keep {
			z = append(z, q.z)
		}
		lvl := median64(z)
		// optional: Restabweichung oertlich nachfuehren (geglaettete Reste der Stuetzstellen)
		const G = 24
		var res []float32
		if rbf {
			res = make([]float32, (G+1)*(G+1))
			for i := range res {
				u, v := float64(i%(G+1))/G*2-1, float64(i/(G+1))/G*2-1
				var sm, sw float64
				for _, q := range keep {
					d := ((q.u-u)*(q.u-u) + (q.v-v)*(q.v-v)) / (2 * .15 * .15)
					w := math.Exp(-d) + 1e-9
					sm += w * (q.z - eval(q.u, q.v, bs))
					sw += w
				}
				res[i] = float32(sm / (sw + .2))
			}
		}
		pfor(im.H, func(a, b int) {
			bs := make([]float64, 16)
			for y := a; y < b; y++ {
				v := (float64(y)+.5)/float64(im.H)*2 - 1
				var m0, m1 float64
				for x := 0; x < im.W; x++ {
					if x%16 == 0 { // stueckweise linear genuegt bei glatter Flaeche
						u0, u1 := (float64(x)+.5)/float64(im.W)*2-1, (float64(x)+16.5)/float64(im.W)*2-1
						m0, m1 = eval(u0, v, bs), eval(u1, v, bs)
						if rbf {
							m0 += float64(gridAt(res, G+1, G+1, (u0+1)/2*G, (v+1)/2*G))
							m1 += float64(gridAt(res, G+1, G+1, (u1+1)/2*G, (v+1)/2*G))
						}
					}
					m := m0 + (m1-m0)*float64(x%16)/16
					i := y*im.W + x
					if div {
						if m > 1e-6 {
							p[i] *= float32(lvl / m)
						}
					} else {
						p[i] -= float32(m - lvl)
					}
				}
			}
		})
		_ = c
	}
	return nil
}

func neutralize(im *Image) {
	var bg [3]float64
	for c := range bg {
		m, s := medMad(im.P[c], 1000000)
		// Modus-Naeherung: Mittel der Werte unterhalb Median+sigma
		var sm float64
		n := 0
		for i := 0; i < len(im.P[c]); i += 7 {
			if v := float64(im.P[c][i]); v < m+s && v > m-3*s {
				sm += v
				n++
			}
		}
		if n > 0 {
			m = sm / float64(n)
		}
		bg[c] = m
	}
	t := (bg[0] + bg[1] + bg[2]) / 3
	for c := range bg {
		d := float32(t - bg[c])
		for i := range im.P[c] {
			im.P[c][i] += d
		}
	}
}

// starColor macht das mittlere Sternlicht weiss
func starColor(im *Image) ([3]float64, int, error) {
	k := [3]float64{1, 1, 1}
	in := findStars(luma(im), im.W, im.H, 20, 1500)
	var rg, bg []float64
	r := clampi(int(math.Ceil(in.FWHM*1.5)), 2, 12)
	for _, s := range in.Stars {
		x, y := int(s.X+.5), int(s.Y+.5)
		if x < 2*r+2 || y < 2*r+2 || x >= im.W-2*r-2 || y >= im.H-2*r-2 {
			continue
		}
		var fl [3]float64
		ok := true
		for c, p := range im.P {
			var ring []float32
			var sm float64
			n := 0
			for dy := -2 * r; dy <= 2*r; dy++ {
				for dx := -2 * r; dx <= 2*r; dx++ {
					v := p[(y+dy)*im.W+x+dx]
					d := dx*dx + dy*dy
					if d <= r*r {
						sm += float64(v)
						n++
						if v > .9 {
							ok = false
						}
					} else if d > 3*r*r {
						ring = append(ring, v)
					}
				}
			}
			fl[c] = sm - float64(n)*float64(median32(ring))
			if !(fl[c] > 0) {
				ok = false
			}
		}
		if ok {
			rg = append(rg, fl[1]/fl[0])
			bg = append(bg, fl[1]/fl[2])
		}
	}
	if len(rg) < 10 {
		return k, 0, errors.New("Zu wenig ungesättigte Sterne für eine Farbkalibrierung gefunden.")
	}
	k[0], k[2] = median64(rg), median64(bg)
	m := math.Cbrt(k[0] * k[2])
	for c := range k {
		k[c] /= m
		b, _ := medMad(im.P[c], 1000000)
		f, bb := float32(k[c]), float32(b)
		for i := range im.P[c] {
			im.P[c][i] = (im.P[c][i]-bb)*f + bb
		}
	}
	neutralize(im)
	return k, len(rg), nil
}

func hsl(im *Image, hue, width, shift, sat, lum float64) {
	eachPx(im, func(p []float32) {
		r, g, b := float64(p[0]), float64(p[1]), float64(p[2])
		mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
		d := mx - mn
		if d < 1e-6 {
			return
		}
		var h float64
		switch mx {
		case r:
			h = math.Mod((g-b)/d+6, 6)
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h *= 60
		q := math.Abs(math.Mod(h-hue+540, 360) - 180)
		t := 1 - q/math.Max(width/2, 1)
		if width >= 360 {
			t = 1
		}
		if t <= 0 {
			return
		}
		t = math.Min(1, t*2)
		t = t * t * (3 - 2*t)
		h = math.Mod(h+shift*t+360, 360) / 60
		L := (r + g + b) / 3
		nd := d * math.Max(0, 1+sat*t)
		x := nd * (1 - math.Abs(math.Mod(h, 2)-1))
		var o [3]float64
		switch int(h) {
		case 0:
			o = [3]float64{nd, x, 0}
		case 1:
			o = [3]float64{x, nd, 0}
		case 2:
			o = [3]float64{0, nd, x}
		case 3:
			o = [3]float64{0, x, nd}
		case 4:
			o = [3]float64{x, 0, nd}
		default:
			o = [3]float64{nd, 0, x}
		}
		m := L*(1+lum*t) - (o[0]+o[1]+o[2])/3
		for c := range o {
			p[c] = float32(math.Max(0, o[c]+m))
		}
	})
}

// atrous: eine Glaettungsstufe des B3-Spline-Wavelets
func atrous(p []float32, w, h, st int) []float32 {
	k := [5]float32{1. / 16, 4. / 16, 6. / 16, 4. / 16, 1. / 16}
	m := func(v, n int) int {
		if v < 0 {
			v = -v
		}
		if v >= n {
			v = 2*n - 2 - v
		}
		return clampi(v, 0, n-1)
	}
	t := make([]float32, len(p))
	o := make([]float32, len(p))
	pfor(h, func(a, b int) {
		for y := a; y < b; y++ {
			for x := 0; x < w; x++ {
				var s float32
				for j := -2; j <= 2; j++ {
					s += p[y*w+m(x+j*st, w)] * k[j+2]
				}
				t[y*w+x] = s
			}
		}
	})
	pfor(h, func(a, b int) {
		for y := a; y < b; y++ {
			var r [5]int
			for j := range r {
				r[j] = m(y+(j-2)*st, h) * w
			}
			for x := 0; x < w; x++ {
				o[y*w+x] = t[r[0]+x]*k[0] + t[r[1]+x]*k[1] + t[r[2]+x]*k[2] + t[r[3]+x]*k[3] + t[r[4]+x]*k[4]
			}
		}
	})
	return o
}

func fillNaN(p []float32) []int {
	var ix []int
	m, _ := medMad(p, 100000)
	for i, v := range p {
		if v != v {
			ix = append(ix, i)
			p[i] = float32(m)
		}
	}
	return ix
}

func denoise(im *Image, amount, color float64, levels int) {
	var ix []int
	for _, p := range im.P {
		ix = fillNaN(p)
	}
	n := im.W * im.H
	one := func(p []float32, k float64) {
		cur := p
		sum := make([]float32, n)
		for l := 0; l < levels; l++ {
			s := atrous(cur, im.W, im.H, 1<<l)
			_, sd := 0.0, 0.0
			d := make([]float32, n)
			for i := range d {
				d[i] = cur[i] - s[i]
			}
			_, sd = medMad(d, 1000000)
			t := float32(k * sd * 2.5)
			for i, v := range d {
				// weiche Schwelle: starke Strukturen bleiben erhalten
				if t > 0 {
					a := v * v
					v *= a / (a + t*t)
				}
				sum[i] += v
			}
			cur = s
		}
		for i := range p {
			p[i] = sum[i] + cur[i]
		}
	}
	if len(im.P) == 3 {
		l, u, v := make([]float32, n), make([]float32, n), make([]float32, n)
		for i := 0; i < n; i++ {
			r, g, b := im.P[0][i], im.P[1][i], im.P[2][i]
			l[i], u[i], v[i] = (r+g+b)/3, r-g, b-g
		}
		one(l, amount)
		one(u, color)
		one(v, color)
		for i := 0; i < n; i++ {
			g := l[i] - (u[i]+v[i])/3
			im.P[0][i], im.P[1][i], im.P[2][i] = u[i]+g, g, v[i]+g
		}
	} else {
		one(im.P[0], amount)
	}
	for _, i := range ix {
		for _, p := range im.P {
			p[i] = nan32
		}
	}
}

func sharpen(im *Image, radius, amount float64, lin bool) {
	l := luma(im)
	b := gaussBlur(l, im.W, im.H, radius)
	d := make([]float32, len(l))
	for i := range d {
		d[i] = l[i] - b[i]
	}
	_, sd := medMad(d, 1000000)
	t := float32(2.5 * sd)
	a := float32(amount)
	pfor(len(l), func(x, y int) {
		for i := x; i < y; i++ {
			v := d[i]
			if v != v {
				continue
			}
			q := v * v
			v *= q / (q + t*t) * a // Rauschen nicht mitschaerfen
			if v < 0 {
				v *= .25 // dunkle Saeume um Sterne daempfen
			}
			for _, p := range im.P {
				p[i] = max(0, p[i]+v)
			}
		}
	})
}

// deconv: Richardson-Lucy auf der Helligkeit, mit Regularisierung und Sternschutz
func deconv(ctx context.Context, im *Image, sigma float64, iter int) error {
	w, h := im.W, im.H
	ix := []int{}
	for _, p := range im.P {
		ix = fillNaN(p)
	}
	l := luma(im)
	lo := l[0]
	for _, v := range l {
		lo = min(lo, v)
	}
	ped := -lo + 1e-4
	o := make([]float32, len(l))
	for i, v := range l {
		l[i] = v + ped
		o[i] = l[i]
	}
	_, nsd := medMad(l, 1000000)
	for k := 0; k < iter; k++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b := gaussBlur(o, w, h, sigma)
		for i := range b {
			b[i] = l[i] / max(b[i], 1e-7)
		}
		c := gaussBlur(b, w, h, sigma)
		for i := range o {
			o[i] *= min(max(c[i], .5), 2)
		}
	}
	bg, _ := medMad(l, 1000000)
	r := clampi(int(math.Ceil(2.5*sigma)), 2, 8)
	eL := envelope(l, w, h, r)
	// Die Rechnung geht von unbeschnittenen Sternen aus. Bei ausgebrannten Kernen faellt sie in der Mitte ab,
	// deshalb darf der Kern eines Sterns nur heller werden; schmaler werden duerfen nur die Flanken.
	ue := make([]float32, len(l))
	for i := range ue {
		ue[i] = max(l[i]-eL[i], 0)
	}
	spitze := morph(ue, w, h, r, true)
	gain := make([]float32, len(l))
	pfor(len(l), func(a, b int) {
		for i := a; i < b; i++ {
			// im reinen Himmel Original behalten, sonst wird Rauschen verstaerkt
			m := float32(clampf((float64(l[i])-bg)/(nsd*6+1e-9)-.3, 0, 1))
			if l[i] > .85 {
				m = 0
			}
			g := float32(1)
			if ex := l[i] - eL[i]; ex > float32(nsd) {
				g = min(max((o[i]-eL[i])/ex, 0), 4)
				if t := (ex/spitze[i] - .55) / .3; t > 0 { // Kern, auch ein flach abgeschnittener
					g = max(g, min(t, 1))
				}
			}
			gain[i] = 1 + (g-1)*m
		}
	})
	// auf den Ueberschuss ueber der oertlichen Umgebung anwenden: keine dunklen Ringe, Farbe bleibt
	for _, p := range im.P {
		e := envelope(p, w, h, r)
		pfor(len(p), func(a, b int) {
			for i := a; i < b; i++ {
				if x := p[i] - e[i]; x > 0 {
					p[i] = e[i] + x*gain[i]
				}
			}
		})
	}
	for _, i := range ix {
		for _, p := range im.P {
			p[i] = nan32
		}
	}
	return nil
}

// morph: gleitendes Maximum oder Minimum im Quadrat der Kantenlaenge 2r+1 (van Herk, Aufwand unabhaengig von r)
func morph(p []float32, w, h, r int, mx bool) []float32 {
	if r < 1 {
		return append([]float32(nil), p...)
	}
	n := 2*r + 1
	rand := float32(math.Inf(1))
	f := func(a, b float32) float32 {
		if b < a || a != a {
			return b
		}
		return a
	}
	if mx {
		rand = -rand
		f = func(a, b float32) float32 {
			if b > a || a != a {
				return b
			}
			return a
		}
	}
	zeile := func(s []float32, m int, g, e, aus []float32) { // s hat m+2r Werte
		N := m + 2*r
		for i := 0; i < N; i++ {
			if i%n == 0 {
				g[i] = s[i]
			} else {
				g[i] = f(g[i-1], s[i])
			}
		}
		for i := N - 1; i >= 0; i-- {
			if i == N-1 || i%n == n-1 {
				e[i] = s[i]
			} else {
				e[i] = f(e[i+1], s[i])
			}
		}
		for i := 0; i < m; i++ {
			aus[i] = f(e[i], g[i+2*r])
		}
	}
	t, o := make([]float32, len(p)), make([]float32, len(p))
	pfor(h, func(a, b int) {
		s, g, e := make([]float32, w+2*r), make([]float32, w+2*r), make([]float32, w+2*r)
		for i := range s {
			s[i] = rand
		}
		for y := a; y < b; y++ {
			copy(s[r:], p[y*w:(y+1)*w])
			zeile(s, w, g, e, t[y*w:(y+1)*w])
		}
	})
	pfor(w, func(a, b int) {
		s, g, e, q := make([]float32, h+2*r), make([]float32, h+2*r), make([]float32, h+2*r), make([]float32, h)
		for i := range s {
			s[i] = rand
		}
		for x := a; x < b; x++ {
			for y := 0; y < h; y++ {
				s[r+y] = t[y*w+x]
			}
			zeile(s, h, g, e, q)
			for y := 0; y < h; y++ {
				o[y*w+x] = q[y]
			}
		}
	})
	return o
}

// envelope: Bild ohne Strukturen kleiner als r (Umgebung der Sterne), ohne Rauschversatz
func envelope(p []float32, w, h, r int) []float32 {
	g := gaussBlur(p, w, h, 1)
	e := gaussBlur(morph(morph(g, w, h, r, false), w, h, r, true), w, h, float64(r)*.5)
	d := make([]float32, 0, 300000)
	for i := 0; i < len(p); i += len(p)/300000 + 1 {
		d = append(d, p[i]-e[i])
	}
	off := median32(d)
	for i := range e {
		e[i] += off
	}
	return e
}

// starsOnly (Art "2") behaelt nur die Sterne, Art "1" entfernt sie, sonst werden sie verkleinert
func reduceStars(im *Image, amount float64, r int, kind string) {
	remove := kind != "0" && kind != ""
	if kind == "2" {
		orig := im.clone()
		reduceStars(im, amount, r, "1")
		for c, p := range im.P {
			for i := range p {
				p[i] = max(orig.P[c][i]-p[i], 0)
			}
		}
		return
	}
	w, h := im.W, im.H
	var ix []int
	for _, p := range im.P {
		ix = fillNaN(p)
	}
	R := 3*r + 2
	l := luma(im)
	eL := envelope(l, w, h, R)
	ex := make([]float32, len(l))
	for i := range ex {
		ex[i] = l[i] - eL[i]
	}
	_, sd := medMad(ex, 1000000)
	mask := make([]float32, len(l))
	for i := range mask {
		if float64(ex[i]) > 5*sd {
			mask[i] = 1
		}
	}
	mask = gaussBlur(morph(mask, w, h, 1+r/2, true), w, h, 1)
	k := float32(amount)
	for _, p := range im.P {
		e := envelope(p, w, h, R)
		x := make([]float32, len(p))
		for i := range x {
			x[i] = max(p[i]-e[i], 0)
		}
		if remove {
			for i := range x {
				x[i] = 0
			}
			k = 1
		} else {
			x = gaussBlur(morph(x, w, h, r, false), w, h, .7)
		}
		for i := range p {
			if q := p[i] - e[i]; q > 0 && q > x[i] {
				p[i] = e[i] + q + (x[i]-q)*mask[i]*k
			}
		}
	}
	for _, i := range ix {
		for _, p := range im.P {
			p[i] = nan32
		}
	}
}

func crop(im *Image, x0, y0, x1, y1 int) *Image {
	o := newImage(x1-x0, y1-y0, len(im.P))
	o.Meta = im.Meta
	for c, p := range im.P {
		for y := y0; y < y1; y++ {
			copy(o.P[c][(y-y0)*o.W:(y-y0+1)*o.W], p[y*im.W+x0:y*im.W+x1])
		}
	}
	return o
}
func rotate(im *Image, deg float64) *Image {
	q := math.Mod(deg+360, 360)
	if q == 0 {
		return im
	}
	if math.Mod(q, 90) == 0 {
		w, h := im.W, im.H
		nw, nh := h, w
		if q == 180 {
			nw, nh = w, h
		}
		o := newImage(nw, nh, len(im.P))
		o.Meta = im.Meta
		for c, p := range im.P {
			for y := 0; y < nh; y++ {
				for x := 0; x < nw; x++ {
					var sx, sy int
					switch q {
					case 90:
						sx, sy = y, h-1-x
					case 180:
						sx, sy = w-1-x, h-1-y
					default:
						sx, sy = w-1-y, x
					}
					o.P[c][y*nw+x] = p[sy*w+sx]
				}
			}
		}
		return o
	}
	s, c := math.Sincos(q * math.Pi / 180)
	W, H := float64(im.W), float64(im.H)
	nw, nh := int(math.Abs(W*c)+math.Abs(H*s)), int(math.Abs(W*s)+math.Abs(H*c))
	// Ziel -> Quelle
	m := &Model{S: 1, Os: 1, Cx: float64(nw-1) / 2, Cy: float64(nh-1) / 2, Ox: (W - 1) / 2, Oy: (H - 1) / 2, H: [9]float64{c, s, 0, -s, c, 0, 0, 0, 1}}
	o, _, _ := warpImage(im, m, Canvas{W: nw, H: nh, S: 1}, makeKernel("lanczos"))
	return o
}
func resize(im *Image, s float64) *Image {
	src := im
	if s < .8 {
		src = &Image{W: im.W, H: im.H, Meta: im.Meta}
		for _, p := range im.P {
			src.P = append(src.P, gaussBlur(p, im.W, im.H, .45/s))
		}
	}
	o, _, _ := warpImage(src, identity(), Canvas{W: max(1, int(float64(im.W)*s)), H: max(1, int(float64(im.H)*s)), S: s}, makeKernel("cubic"))
	// halbe Randpixel auffuellen
	for _, p := range o.P {
		for y := 0; y < o.H; y++ {
			for x := 0; x < o.W; x++ {
				if i := y*o.W + x; isNaN(p[i]) && (x == 0 || y == 0 || x == o.W-1 || y == o.H-1) {
					p[i] = p[clampi(y, 1, max(1, o.H-2))*o.W+clampi(x, 1, max(1, o.W-2))]
				}
			}
		}
	}
	return o
}

// combine setzt Einzelstapel zu einem Farbbild zusammen; Channels[i] = Rolle (R,G,B,L,RGB) der Datei i
func (a *App) combine(ctx context.Context, g Args) error {
	if len(g.Files) == 0 {
		return errors.New("Wähle mindestens eine Datei aus.")
	}
	if len(g.Files) != len(g.Channels) {
		return errors.New("Jeder Datei muss ein Kanal zugeordnet sein.")
	}
	var refStars []Star
	var W, H int
	var sum [3][]float32
	var cnt [3]float32
	var L []float32
	var exp float64
	kn := makeKernel("lanczos")
	for i, p := range g.Files {
		a.progress(float64(i)/float64(len(g.Files)), "Kanäle kombinieren: %s", filepath.Base(p))
		im, err := loadImage(p, false)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		exp += im.Meta.Exp
		zeroToNaN(im)
		in := findStars(luma(im), im.W, im.H, 8, 800)
		if i == 0 {
			refStars, W, H = in.Stars, im.W, im.H
			for c := range sum {
				sum[c] = make([]float32, W*H)
			}
		} else if m := matchStars(refStars, in.Stars, im.W, im.H, "auto"); m != nil {
			im, _, _ = warpImage(im, m.Inv, Canvas{W: W, H: H, S: 1}, kn)
		} else if im.W != W || im.H != H {
			return fmt.Errorf("%s passt nicht zum ersten Bild (andere Größe und keine gemeinsamen Sterne)", filepath.Base(p))
		} else {
			a.logf("warn", "%s ließ sich nicht an Sternen ausrichten und wird unverändert benutzt", filepath.Base(p))
		}
		wt := float32(1)
		if i < len(g.Weights) && g.Weights[i] > 0 {
			wt = float32(clampf(g.Weights[i], .05, 20))
		}
		add := func(c int, q []float32) {
			m, _ := medMad(q, 500000)
			k := wt
			if g.f("match", 0) > 0 { // schwache Kanaele auf gleiche Signalstaerke heben
				if s := pct(q, .995) - m; s > 1e-9 {
					k *= float32(.02 / s)
				}
			}
			b := float32(m)
			for i, v := range q {
				sum[c][i] += (v-b)*k + b
			}
			cnt[c]++
		}
		one := im.P[0]
		if len(im.P) == 3 && g.Channels[i] != "RGB" {
			one = make([]float32, W*H)
			for k := range one {
				one[k] = (im.P[0][k] + im.P[1][k] + im.P[2][k]) / 3
			}
		}
		switch g.Channels[i] {
		case "R":
			add(0, one)
		case "G":
			add(1, one)
		case "B":
			add(2, one)
		case "GB":
			add(1, one)
			add(2, one)
		case "L":
			L = one
		case "RGB":
			for c := 0; c < 3; c++ {
				add(c, im.P[min(c, len(im.P)-1)])
			}
		default:
			return errors.New("Unbekannter Kanal")
		}
	}
	for c := range cnt {
		if cnt[c] == 0 {
			return fmt.Errorf("Für %s ist keine Datei zugeordnet.", []string{"Rot", "Grün", "Blau"}[c])
		}
	}
	im := &Image{W: W, H: H, Meta: Meta{Exp: exp, Temp: math.NaN()}}
	for c := range sum {
		for i := range sum[c] {
			sum[c][i] /= cnt[c]
		}
		im.P = append(im.P, sum[c])
	}
	if g.f("balance", 1) > 0 { // Rauschen/Hintergrund der Kanaele angleichen
		neutralize(im)
	}
	if L != nil {
		// Luminanz auf den Bereich der Farbhelligkeit bringen und einsetzen
		lm, _ := medMad(L, 1000000)
		avg := make([]float32, W*H)
		for i := range avg {
			avg[i] = (im.P[0][i] + im.P[1][i] + im.P[2][i]) / 3
		}
		am, _ := medMad(avg, 1000000)
		hiOf := func(p []float32) float64 {
			var s []float32
			for i := 0; i < len(p); i += len(p)/200000 + 1 {
				if p[i] == p[i] {
					s = append(s, p[i])
				}
			}
			sort.Slice(s, func(a, b int) bool { return s[a] < s[b] })
			if len(s) == 0 {
				return 1
			}
			return float64(s[len(s)*995/1000])
		}
		k := (hiOf(avg) - am) / math.Max(hiOf(L)-lm, 1e-9)
		for i := range avg {
			d := (L[i]-float32(lm))*float32(k) + float32(am) - avg[i]
			for c := range im.P {
				im.P[c][i] += d
			}
		}
	}
	a.setDoc(newDoc(a, im, "Farbbild"))
	a.logf("ok", "%d Dateien zu einem Farbbild kombiniert", len(g.Files))
	return nil
}

// pct liefert ein Quantil aus einer Stichprobe
func pct(p []float32, q float64) float64 {
	s := make([]float32, 0, 200001)
	for i := 0; i < len(p); i += len(p)/200000 + 1 {
		if p[i] == p[i] {
			s = append(s, p[i])
		}
	}
	if len(s) == 0 {
		return 0
	}
	return float64(kth(s, clampi(int(q*float64(len(s))), 0, len(s)-1)))
}

// banding entfernt waagerechte bzw. senkrechte Streifen des Sensors
func banding(im *Image, amount float64, vert bool) {
	for _, p := range im.P {
		med, sd := medMad(p, 1000000)
		n, m := im.H, im.W
		if vert {
			n, m = m, n
		}
		at := func(l, k int) int {
			if vert {
				return k*im.W + l
			}
			return l*im.W + k
		}
		lv := make([]float32, n)
		pfor(n, func(a, b int) {
			buf := make([]float32, 0, m)
			for l := a; l < b; l++ {
				buf = buf[:0]
				for k := 0; k < m; k++ {
					if v := p[at(l, k)]; float64(v) < med+2.5*sd && float64(v) > med-6*sd {
						buf = append(buf, v)
					}
				}
				lv[l] = nan32
				if len(buf) > m/10 {
					lv[l] = median32(buf)
				}
			}
		})
		// langsame Verlaeufe stehen lassen, nur schmale Streifen abziehen
		sm := make([]float32, n)
		for l := range sm {
			var w []float32
			for d := -24; d <= 24; d++ {
				if l+d >= 0 && l+d < n && lv[l+d] == lv[l+d] {
					w = append(w, lv[l+d])
				}
			}
			if len(w) > 0 {
				sm[l] = median32(w)
			}
		}
		for l := 0; l < n; l++ {
			if lv[l] != lv[l] {
				continue
			}
			d := (lv[l] - sm[l]) * float32(amount)
			for k := 0; k < m; k++ {
				p[at(l, k)] -= d
			}
		}
	}
}

// blurBig: weites Glaetten ueber ein verkleinertes Bild
func blurBig(p []float32, w, h int, sigma float64) func(x, y int) float32 {
	im := &Image{W: w, H: h, P: [][]float32{p}}
	k := 1.0
	for sigma/k > 4 && im.W > 8 && im.H > 8 {
		im = half(im)
		k *= 2
	}
	g := gaussBlur(im.P[0], im.W, im.H, sigma/k)
	return func(x, y int) float32 {
		return gridAt(g, im.W, im.H, (float64(x)+.5)/k-.5, (float64(y)+.5)/k-.5)
	}
}

func localContrast(im *Image, amount, core, size float64) {
	l := luma(im)
	bg, sd := medMad(l, 1000000)
	hi := pct(l, .999)
	// die Umgebung ohne Sterne messen, sonst entstehen dunkle Hoefe um helle Sterne
	r := clampi(min(im.W, im.H)/150, 3, 12)
	of := morph(morph(l, im.W, im.H, r, false), im.W, im.H, r, true)
	for i := range of {
		of[i] = min(l[i], of[i]+float32(3*sd))
	}
	b := blurBig(of, im.W, im.H, math.Max(2, size/100*float64(min(im.W, im.H))))
	rg := math.Max(hi-bg, 1e-9)
	pfor(im.H, func(ya, yb int) {
		for y := ya; y < yb; y++ {
			for x := 0; x < im.W; x++ {
				i := y*im.W + x
				m := float64(b(x, y))
				v := float64(l[i])
				if v != v || m != m || v-bg < 1e-9 {
					continue
				}
				// Himmel und Sternspitzen schonen
				mask := clampf((m-bg)/(3*sd+1e-9)-.5, 0, 1)
				d := (v - m) / rg
				d = d / (1 + 4*math.Abs(d))
				n := v + amount*d*rg*mask
				if core > 0 { // helle Kerne zurueckholen
					t := clampf((m-bg)/rg, 0, 1)
					n = bg + (n-bg)/(1+core*2*t) // streng steigend, damit Helles nie dunkler als seine Umgebung wird
				}
				g := float32(math.Max(n-bg, 0) / (v - bg))
				for _, p := range im.P {
					p[i] = float32(bg) + (p[i]-float32(bg))*g
				}
			}
		}
	})
}

// blend rechnet ein zweites Bild ein, z. B. Sterne in einen Kometenstapel
func (a *App) blend(im *Image, g Args) error {
	if len(g.Files) != 1 || g.Files[0] == "" {
		return errors.New("Wähle zuerst das zweite Bild aus.")
	}
	o, err := loadImage(g.Files[0], false)
	if err != nil {
		return err
	}
	if o.CFA != nil {
		o = debayer(o, "hq")
	}
	if o.W != im.W || o.H != im.H {
		x, y := findStars(luma(im), im.W, im.H, 8, 800), findStars(luma(o), o.W, o.H, 8, 800)
		m := matchStars(x.Stars, y.Stars, o.W, o.H, "auto")
		if m == nil {
			return errors.New("Die Bilder sind verschieden groß und lassen sich nicht an Sternen ausrichten.")
		}
		o, _, _ = warpImage(o, m.Inv, Canvas{W: im.W, H: im.H, S: 1}, makeKernel("lanczos"))
	}
	s := float32(g.f("amount", 1))
	for c, p := range im.P {
		q := o.P[min(c, len(o.P)-1)]
		if len(im.P) == 1 && len(o.P) == 3 {
			q = luma(o)
		}
		m1, _ := medMad(p, 1000000)
		m2, _ := medMad(q, 1000000)
		b1, b2 := float32(m1), float32(m2)
		mode := g.S["mode"]
		pfor(len(p), func(x, y int) {
			for i := x; i < y; i++ {
				v, w := p[i], q[i]
				if w != w {
					continue
				}
				if v != v {
					p[i] = w
					continue
				}
				switch mode {
				case "add":
					p[i] = v + (w-b2)*s
				case "screen":
					p[i] = 1 - (1-v)*(1-min(max((w-b2)*s, 0), 1))
				case "mean":
					p[i] = v + (w-v)*s*.5
				default: // aufhellen, auf gleichen Himmel bezogen
					p[i] = max(v, (w-b2)*s+b1)
				}
			}
		})
	}
	return nil
}
