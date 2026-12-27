// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

/*
#include "ki.h"
*/
import "C"
import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"
)

// Eigene, mit simulierten Himmelsaufnahmen trainierte Netze (siehe ki-training im Quellcode)
//
//go:embed ki/rauschen.bin
var kiRauschen []byte

//go:embed ki/sterne.bin
var kiSterne []byte

//go:embed ki/schaerfen.bin
var kiSchaerfen []byte

//go:embed ki/hintergrund.bin
var kiHimmel []byte

func kiDaten(name string) []byte {
	return map[string][]byte{"rauschen": kiRauschen, "sterne": kiSterne, "schaerfen": kiSchaerfen, "hintergrund": kiHimmel}[name]
}

// kiCPU rechnet eine Kachel auf dem Prozessor
func kiCPU(name string, ein, aus []float32, h, w int) error {
	n, err := kiNetz(name)
	if err != nil {
		return err
	}
	if C.ki_rechnen(n, (*C.float)(&ein[0]), (*C.float)(&aus[0]), C.int(h), C.int(w)) != 0 {
		return errors.New("Zu wenig Arbeitsspeicher für die KI")
	}
	return nil
}
func (a *App) gpuAn() bool { return a.Set.GPU != "aus" }

var (
	kiMu    sync.Mutex
	kiNetze = map[string]*C.ki_netz{}
)

func kiNetz(name string) (*C.ki_netz, error) {
	kiMu.Lock()
	defer kiMu.Unlock()
	if n := kiNetze[name]; n != nil {
		return n, nil
	}
	d := kiDaten(name)
	if len(d) == 0 {
		return nil, errors.New("KI-Modell fehlt")
	}
	n := C.ki_laden(unsafe.Pointer(&d[0]), C.size_t(len(d)))
	if n == nil {
		return nil, errors.New("KI-Modell ist beschädigt")
	}
	kiNetze[name] = n
	return n, nil
}

// kiRun wendet ein Netz auf drei Ebenen mit Werten 0..1 an, in ueberlappenden, weich verblendeten Kacheln
func kiRun(ctx context.Context, a *App, name, label string, in [3][]float32, w, h int, p0, p1 float64) ([3][]float32, error) {
	var out [3][]float32
	const T, M = 384, 40 // Kachel; Rand M wird verworfen, die naechsten M verblendet
	step := T - 3*M
	for c := range out {
		out[c] = make([]float32, w*h)
	}
	ws := make([]float32, w*h)
	var pos [][2]int
	axis := func(n int) (o []int) {
		for p := -M; ; p += step {
			o = append(o, p)
			if p+T-M >= n {
				return
			}
		}
	}
	for _, y := range axis(h) {
		for _, x := range axis(w) {
			pos = append(pos, [2]int{x, y})
		}
	}
	mir := func(v, n int) int {
		if n == 1 {
			return 0
		}
		v = ((v % (2*n - 2)) + 2*n - 2) % (2*n - 2)
		if v >= n {
			v = 2*n - 2 - v
		}
		return v
	}
	ramp := make([]float32, T)
	for i := range ramp {
		d := min(i, T-1-i)
		ramp[i] = float32(clampf((float64(d-M)+.5)/M, 0, 1))
	}
	var mu sync.Mutex
	done := 0
	err := each(ctx, len(pos), kerne(), func(i int) error {
		x0, y0 := pos[i][0], pos[i][1]
		b, r := make([]float32, 3*T*T), make([]float32, 3*T*T)
		for c := 0; c < 3; c++ {
			for y := 0; y < T; y++ {
				s := in[c][mir(y0+y, h)*w:]
				for x := 0; x < T; x++ {
					b[(c*T+y)*T+x] = s[mir(x0+x, w)]
				}
			}
		}
		if !a.gpuAn() || !gpu.rechne(a, name, b, r, T, T) {
			if err := kiCPU(name, b, r, T, T); err != nil {
				return err
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for y := max(0, M-0); y < T-M; y++ {
			Y := y0 + y
			if Y < 0 || Y >= h {
				continue
			}
			for x := M; x < T-M; x++ {
				X := x0 + x
				if X < 0 || X >= w {
					continue
				}
				g := ramp[y]*ramp[x] + 1e-6
				k := Y*w + X
				ws[k] += g
				for c := 0; c < 3; c++ {
					out[c][k] += r[(c*T+y)*T+x] * g
				}
			}
		}
		done++
		a.progress(p0+(p1-p0)*float64(done)/float64(len(pos)), "%s: %d %%", label, done*100/len(pos))
		return nil
	})
	if err != nil {
		return out, err
	}
	for c := range out {
		for k := range out[c] {
			out[c][k] /= ws[k]
		}
	}
	return out, nil
}

// kiSpace bringt ein Bild in den Helligkeitsbereich, in dem die Netze trainiert wurden, und zurueck
type kiSpace struct {
	lin   bool
	c0, m [3]float32
	bad   []int
}

func toKI(im *Image, lin bool) (*kiSpace, [3][]float32) {
	s := &kiSpace{lin: lin}
	var o [3][]float32
	for _, p := range im.P {
		s.bad = fillNaN(p)
	}
	for c := 0; c < 3; c++ {
		if c >= len(im.P) {
			o[c], s.c0[c], s.m[c] = o[0], s.c0[0], s.m[0]
			continue
		}
		p := im.P[c]
		if lin {
			md, sd := medMad(p, 1000000)
			// Nach dem Entrauschen ist die Streuung winzig; ohne Untergrenze wuerde viel zu hart gestreckt
			sd = math.Max(math.Max(sd, .8*im.Meta.KISig[c]), math.Max(1e-7, (pct(p, .99)-md)/250))
			if im.Meta.KISig[c] == 0 {
				im.Meta.KISig[c] = sd
			}
			lo := math.Min(md-4*sd, pct(p, .0005))
			s.c0[c] = float32(lo)
			s.m[c] = mtf(.2, float32(clampf((md-lo)/(1-lo), 1e-7, .99)))
		}
		q := make([]float32, len(p))
		pfor(len(p), func(a, b int) {
			for i := a; i < b; i++ {
				q[i] = s.fwd(c, p[i])
			}
		})
		o[c] = q
	}
	return s, o
}
func (s *kiSpace) fwd(c int, v float32) float32 {
	if s.lin {
		return mtf(s.m[c], (v-s.c0[c])/(1-s.c0[c]))
	}
	return min(max(v, 0), 1)
}
func (s *kiSpace) inv(c int, y float32) float32 {
	if s.lin {
		return mtf(1-s.m[c], y)*(1-s.c0[c]) + s.c0[c]
	}
	return min(max(y, 0), 1)
}

// put schreibt nur die Aenderung zurueck, damit Werte ausserhalb des Netzbereichs erhalten bleiben
func (s *kiSpace) put(im *Image, in, out [3][]float32) {
	for c, p := range im.P {
		q, r := in[c], out[c]
		if len(im.P) == 1 {
			r = make([]float32, len(p))
			for i := range r {
				r[i] = (out[0][i] + out[1][i] + out[2][i]) / 3
			}
		}
		pfor(len(p), func(a, b int) {
			for i := a; i < b; i++ {
				p[i] += s.inv(c, r[i]) - s.inv(c, q[i])
			}
		})
	}
	for _, i := range s.bad {
		for _, p := range im.P {
			p[i] = nan32
		}
	}
}

func kiDenoise(ctx context.Context, a *App, im *Image, lin bool, lum, col, p0, p1 float64) error {
	s, in := toKI(im, lin)
	o, err := kiRun(ctx, a, "rauschen", "KI entrauscht", in, im.W, im.H, p0, p1)
	if err != nil {
		return err
	}
	l, k := float32(lum), float32(col)
	pfor(im.W*im.H, func(x, y int) {
		for i := x; i < y; i++ {
			var d [3]float32
			for c := range d {
				d[c] = o[c][i] - in[c][i]
			}
			m := (d[0] + d[1] + d[2]) / 3
			for c := range d {
				t := min(max((.985-in[c][i])/.08, 0), 1) // ausgebrannte Sterne nicht anfassen
				o[c][i] = in[c][i] + (m*l+(d[c]-m)*k)*t
			}
		}
	})
	s.put(im, in, o)
	return nil
}

// ziel: "" alles, "sterne" oder "nebel" nur diesen Anteil
func kiSharpen(ctx context.Context, a *App, im *Image, lin bool, ziel string, amount, p0, p1 float64) error {
	s, in := toKI(im, lin)
	var maske []float32
	if ziel == "sterne" || ziel == "nebel" {
		pm := p0 + (p1-p0)/2
		sl, err := kiRun(ctx, a, "sterne", "KI trennt Sterne", in, im.W, im.H, p0, pm)
		if err != nil {
			return err
		}
		p0 = pm
		m := make([]float32, im.W*im.H)
		pfor(len(m), func(a, b int) {
			for i := a; i < b; i++ {
				d := max(in[0][i]-sl[0][i], in[1][i]-sl[1][i], in[2][i]-sl[2][i])
				m[i] = min(max(d-.015, 0)/.05, 1)
			}
		})
		m = gaussBlur(morph(m, im.W, im.H, 2, true), im.W, im.H, 1.5)
		if ziel == "nebel" {
			for i := range m {
				m[i] = 1 - m[i]
			}
		}
		maske = m
	}
	o, err := kiRun(ctx, a, "schaerfen", "KI schärft", in, im.W, im.H, p0, p1)
	if err != nil {
		return err
	}
	k := float32(amount)
	for c := range o {
		q, r := in[c], o[c]
		pfor(len(r), func(a, b int) {
			for i := a; i < b; i++ {
				t := k
				if maske != nil {
					t *= maske[i]
				}
				r[i] = q[i] + (r[i]-q[i])*t
			}
		})
	}
	s.put(im, in, o)
	return nil
}

// unscreen begrenzt das sternlose Bild sl: Sterne machen ein Bild nur heller
func unscreen(in, sl [3][]float32) {
	for c := range sl {
		q, r := in[c], sl[c]
		pfor(len(r), func(a, b int) {
			for i := a; i < b; i++ {
				r[i] = min(max(r[i], 0), q[i])
			}
		})
	}
}

// behalteFlaechen: als Stern darf nur verschwinden, was sich schmal ueber seine Umgebung erhebt.
// Untergrenze fuer das sternlose Bild ist deshalb das Original ohne schmale Spitzen; Galaxien und Nebel bleiben ganz.
func behalteFlaechen(in, sl [3][]float32, w, h int) {
	r := min(clampi(min(w, h)/20, 32, 90), min(w, h)/4)
	if r < 3 {
		return
	}
	for c := range sl {
		u := gaussBlur(morph(morph(in[c], w, h, r, false), w, h, r, true), w, h, float64(r)/3)
		q, s := in[c], sl[c]
		pfor(len(s), func(a, b int) {
			for i := a; i < b; i++ {
				s[i] = max(s[i], min(q[i], u[i]))
			}
		})
	}
}

// starLayer loest die Sterne als eigene Ebene heraus und verkleinert sie farbtreu
func starLayer(in, sl [3][]float32, amount, sat float64) (st [3][]float32) {
	n := len(in[0])
	for c := range st {
		st[c] = make([]float32, n)
	}
	mm, sa := float32(.5+.42*amount), float32(sat)
	pfor(n, func(a, b int) {
		for i := a; i < b; i++ {
			var v [3]float32
			var mx, av float32
			for c := range v {
				v[c] = 1 - (1-in[c][i])/max(1-sl[c][i], 1e-4)
				mx = max(mx, v[c])
				av += v[c] / 3
			}
			if mx <= 0 {
				continue
			}
			g := mtf(mm, mx) / mx // eine gemeinsame Kurve fuer alle Farben, sonst entstehen Farbringe
			for c := range v {
				st[c][i] = min(max((av+(v[c]-av)*sa)*g, 0), 1)
			}
		}
	})
	return
}

// kiStars: mode "weg" = sternlos, "nur" = nur Sterne, "klein" = verkleinern
func kiStars(ctx context.Context, a *App, im *Image, lin bool, mode string, amount, p0, p1 float64) error {
	if mode == "nur" {
		orig := im.clone()
		if err := kiStars(ctx, a, im, lin, "weg", 1, p0, p1); err != nil {
			return err
		}
		for c, p := range im.P {
			for i := range p {
				p[i] = max(orig.P[c][i]-p[i], 0)
			}
		}
		return nil
	}
	s, in := toKI(im, lin)
	o, err := kiRun(ctx, a, "sterne", "KI trennt Sterne", in, im.W, im.H, p0, p1)
	if err != nil {
		return err
	}
	unscreen(in, o)
	behalteFlaechen(in, o, im.W, im.H)
	if mode == "klein" {
		st := starLayer(in, o, amount, 1)
		for c := range o {
			r, t := o[c], st[c]
			pfor(len(r), func(a, b int) {
				for i := a; i < b; i++ {
					r[i] = 1 - (1-r[i])*(1-t[i])
				}
			})
		}
	}
	s.put(im, in, o)
	return nil
}

// kiAuto untersucht das Bild und waehlt danach die ganze Bearbeitung selbst
func kiAuto(ctx context.Context, a *App, im *Image, lin bool, g Args) (*Image, bool, error) {
	str := g.f("amount", 1)
	if lin {
		a.progress(-1, "KI-Automatik: Hintergrund")
		if bg, err := kiHintergrund(a, im, .25, g.Rects); err == nil {
			bg.anwenden(im, false, false)
		} else {
			a.logf("warn", "KI-Automatik: Hintergrund bleibt unverändert (%v)", err)
		}
		if len(im.P) == 3 {
			if _, n, err := starColor(im); err != nil {
				neutralize(im)
				a.logf("info", "KI-Automatik: zu wenig Sterne für die Farbkalibrierung, nur Himmel neutralisiert")
			} else {
				a.logf("info", "KI-Automatik: Farben an %d Sternen kalibriert", n)
			}
		}
	}
	// Bild untersuchen
	st := findStars(luma(im), im.W, im.H, 12, 2000)
	s, q := toKI(im, lin)
	ns := 0.0
	for c := range q {
		ns = math.Max(ns, pixNoise(q[c], im.W, im.H))
	}
	dens := float64(st.Count) / (float64(im.W) * float64(im.H) / 1e6)
	den := clampf((.45+ns*18)*str, 0, 1)
	shp := clampf((st.FWHM-1.7)/2.2, 0, .85) * str
	red := clampf(.12+dens/1200, .12, .45) * str
	a.logf("info", "KI-Analyse: Rauschen %.1f %%, %d Sterne, FWHM %.1f px. Entrauschen %.0f %%, Schärfen %.0f %%, Sterne verkleinern %.0f %%", ns*100, st.Count, st.FWHM, den*100, shp*100, red*100)
	// alle Netze arbeiten nacheinander im selben Helligkeitsbereich
	mix := func(o [3][]float32, k, kc float64, guard bool) {
		l, m := float32(k), float32(kc)
		pfor(im.W*im.H, func(x, y int) {
			for i := x; i < y; i++ {
				var d [3]float32
				for c := range d {
					d[c] = o[c][i] - q[c][i]
				}
				av := (d[0] + d[1] + d[2]) / 3
				for c := range d {
					t := float32(1)
					if guard {
						t = min(max((.985-q[c][i])/.08, 0), 1)
					}
					o[c][i] = min(max(q[c][i]+(av*l+(d[c]-av)*m)*t, 0), 1)
				}
			}
		})
		q = o
	}
	o, err := kiRun(ctx, a, "rauschen", "KI entrauscht", q, im.W, im.H, .05, .35)
	if err != nil {
		return nil, lin, err
	}
	mix(o, den, math.Min(1, den+.2), true)
	if shp > .05 {
		if o, err = kiRun(ctx, a, "schaerfen", "KI schärft", q, im.W, im.H, .35, .65); err != nil {
			return nil, lin, err
		}
		mix(o, math.Min(shp, 1), math.Min(shp, 1), false)
	}
	var stars [3][]float32
	if st.Count > 5 {
		if o, err = kiRun(ctx, a, "sterne", "KI trennt Sterne", q, im.W, im.H, .65, .95); err != nil {
			return nil, lin, err
		}
		unscreen(q, o)
		behalteFlaechen(q, o, im.W, im.H)
		stars = starLayer(q, o, math.Min(red, .9), 1.1)
		q = o
	}
	// sternloses Bild zurueck in Originalwerte
	for c, p := range im.P {
		r := q[c]
		pfor(len(p), func(x, y int) {
			for i := x; i < y; i++ {
				p[i] = s.inv(c, r[i])
			}
		})
	}
	if lin {
		// helle Objekte brauchen eine sanftere Streckung
		l := luma(im)
		m, _ := medMad(l, 1000000)
		sd := 0.0
		for c := range im.P {
			sd += im.Meta.KISig[c] / float64(len(im.P))
		}
		ext := (pct(l, .97) - m) / math.Max(sd, 1e-7)
		t := clampf(0.17-.042*math.Log10(1+math.Max(0, ext)/8), .09, .17)
		v := Stretch{Set: true, Auto: true, Strength: t, Sat: .06, Contrast: .2, Method: "farbe"}
		if len(im.P) == 1 {
			v.Method, v.Sat = "mtf", 0
		}
		v.floor = sd // Rauschen vor dem Entrauschen bestimmt den Schwarzpunkt
		sk := v.params(im)
		v2 := v
		v2.Method, v2.Sat = "mtf", 0
		sk2 := v2.params(im)
		eachPx(im, func(p []float32) {
			if len(p) == 3 {
				// reine Farberhaltung wirkt bei Emissionsnebeln schrill: mit der weicheren Kanalstreckung mischen
				q := []float32{p[0], p[1], p[2]}
				sk2.apply(q)
				sk.apply(p)
				for c := range p {
					p[c] = p[c]*.45 + q[c]*.55
				}
			} else {
				sk.apply(p)
			}
			if len(p) == 3 { // reines Grün gibt es am Himmel kaum, es stammt meist vom Sensor
				if t := (p[0] + p[2]) / 2; p[1] > t {
					p[1] += (t - p[1]) * .6
				}
			}
		})
		if core := (pct(l, .995) - m) / math.Max(sd, 1e-7); core > 60 { // sehr helles Objekt: Kern zurueckholen
			localContrast(im, .5, clampf(.1+math.Log10(core/60)*.4, .1, .5), 3)
			a.logf("info", "KI-Automatik: heller Kern erkannt, Zeichnung zurückgeholt")
		}
		a.logf("info", "KI-Automatik: Himmel auf %.0f %% Helligkeit gestreckt", t*100)
	}
	if stars[0] != nil {
		for c, p := range im.P {
			t := stars[c]
			pfor(len(p), func(x, y int) {
				for i := x; i < y; i++ {
					p[i] = 1 - (1-min(max(p[i], 0), 1))*(1-t[i])
				}
			})
		}
	}
	for _, i := range s.bad {
		for _, p := range im.P {
			p[i] = nan32
		}
	}
	return im, false, nil
}

func kiInfo() string {
	if C.ki_schnell() != 0 {
		return "AVX2"
	}
	return fmt.Sprint("SSE")
}
