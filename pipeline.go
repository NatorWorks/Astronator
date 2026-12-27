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
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type Settings struct {
	OutDir      string
	MemGB       float64
	Bayer       string // auto|RGGB|...|mono
	Debayer     string // hq|bilinear|hoo
	Cosmetic    bool
	HotK        float64
	SaveMasters bool
	StarK       float64
	MaxStars    int
	KeepPct     float64
	RegMode     string // stars|none|comet
	Model       string // auto|sim|aff|hom|p2|p3
	RefID       int
	Canvas      string // union|ref|inter
	Interp      string // lanczos|cubic|linear|nearest
	Scale       float64
	Norm        string // full|add|none
	LNC         int
	LNCIter     int
	Combine     string // mean|median|max|min
	Reject      string // auto|none|sigma|winsor|mad|linfit
	KLow, KHigh float64
	Iter        int
	Weight      string // quality|noise|fwhm|stars|equal
	Feather     float64
	Drizzle     bool
	Pixfrac     float64
	SplitFilter bool
	SplitSess   bool
	DarkOpt     bool
	HDR         bool
	Maps        bool
	Clouds      bool   // bewoelkte Bilder auslassen
	GPU         string // auto|aus
}

func defaults() Settings {
	m := 4.0
	if g := speicherGB(); g > 0 { // hoechstens die Haelfte des eingebauten Speichers
		m = clampf(math.Floor(g/2), 1, 8)
	}
	return Settings{GPU: "auto", MemGB: m, Bayer: "auto", Debayer: "hq", Cosmetic: true, HotK: 8, SaveMasters: true, StarK: 6, MaxStars: 800, KeepPct: 100,
		RegMode: "stars", Model: "auto", Canvas: "ref", Interp: "lanczos", Scale: 1, Norm: "full", LNC: 1, LNCIter: 3, Combine: "mean",
		Reject: "auto", KLow: 3, KHigh: 3, Iter: 3, Weight: "quality", Feather: 5, Pixfrac: .8, SplitFilter: true, Clouds: true}
}
func (s *Settings) sane() {
	d := defaults()
	pick := func(v *string, def string, opts string) {
		if !slices.Contains(strings.Fields(opts), *v) {
			*v = def
		}
	}
	pick(&s.Bayer, d.Bayer, "auto RGGB BGGR GRBG GBRG mono")
	pick(&s.Debayer, d.Debayer, "hq bilinear hoo ha oiii")
	pick(&s.RegMode, d.RegMode, "stars none comet")
	pick(&s.Model, d.Model, "auto sim aff hom p2 p3")
	pick(&s.Canvas, d.Canvas, "union ref inter")
	pick(&s.Interp, d.Interp, "lanczos cubic linear nearest")
	pick(&s.Norm, d.Norm, "full add none")
	pick(&s.Combine, d.Combine, "mean median max min")
	pick(&s.Reject, d.Reject, "auto none sigma winsor mad linfit")
	pick(&s.Weight, d.Weight, "quality noise fwhm stars equal")
	pick(&s.GPU, d.GPU, "auto aus")
	s.MemGB = clampf(s.MemGB, 1, 256)
	s.HotK = clampf(s.HotK, 3, 100)
	s.StarK = clampf(s.StarK, 2, 200)
	s.MaxStars = clampi(s.MaxStars, 50, 5000)
	s.KeepPct = clampf(s.KeepPct, 5, 100)
	s.Scale = clampf(s.Scale, .25, 3)
	s.LNC = clampi(s.LNC, 0, 4)
	s.LNCIter = clampi(s.LNCIter, 1, 10)
	s.KLow = clampf(s.KLow, .5, 20)
	s.KHigh = clampf(s.KHigh, .5, 20)
	s.Iter = clampi(s.Iter, 1, 10)
	s.Feather = clampf(s.Feather, 0, 50)
	s.Pixfrac = clampf(s.Pixfrac, .1, 1)
}

type Frame struct {
	ID       int
	Path     string
	Type     string // light dark flat bias darkflat
	Session  int    // 0 = alle
	On       bool
	W, H, C  int
	Exp, ISO float64
	Temp     float64
	Filter   string
	Camera   string
	Bayer    string
	Kind     string
	TimeMS   int64
	Err      string
	Stars    int
	FWHM     float64
	Ecc      float64
	BG       float64
	Noise    float64
	Score    float64
	Reg      string // "", "ref", "ok", "fehler"
	RMS      float64
	NMatch   int
	Rot      float64
	Mark     *[2]float64 // Kometenposition in Bildkoordinaten
	Master   bool        // Datei ist bereits ein fertiger Master
	DarkK    float64     // benutzter Dunkelstromfaktor
	Transp   float64     // Durchsicht in Prozent des besten Himmels der Serie
	Cloud    bool        // wegen Wolken ausgelassen

	sat float32 // ab hier gilt ein Pixel als ueberbelichtet (0 = unbekannt)

	cal            *Store
	calKey, regKey string
	stars          []Star
	match          *Match
	warp           *warped
}

// warped: registriertes Bild samt Kachelstatistik
type warped struct {
	st     *Store
	gw, gh int
	T      [][]float32 // Kachelmediane je Kanal
	noise  []float64
	y0, y1 int
	off    [][]float32
	scale  float64
	fea    []float32
	neb    float64 // Helligkeit flaechiger Objekte gegen das Referenzbild (0 = nicht messbar)
	spread float64 // oertliche Streuung davon
}

const cellPx = 32

type Canvas struct {
	W, H   int
	X0, Y0 float64
	S      float64
}

type App struct {
	mu      sync.Mutex
	Frames  []*Frame
	Set     Settings
	nextID  int
	tmp     string
	cancel  context.CancelFunc
	job     string
	prog    float64
	progTxt string
	log     []logLine
	ver     int64
	subs    map[chan struct{}]bool
	doc     *Doc
	canvas  Canvas
	refID   int
	Results []Result
	view    viewCache
	jobErr  string
	jobN    int
	lastJob string
	live    liveT
	saveMu  sync.Mutex
	sprache string
}
type Result struct {
	Path, Name string
	W, H, C, N int
}
type logLine struct {
	T, L, S string
}

func (a *App) notify() {
	a.ver++
	for c := range a.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}
func (a *App) logf(l, f string, v ...any) {
	a.mu.Lock()
	a.log = append(a.log, logLine{time.Now().Format("15:04:05"), l, fmt.Sprintf(f, v...)})
	if len(a.log) > 500 {
		a.log = a.log[len(a.log)-500:]
	}
	a.notify()
	a.mu.Unlock()
}
func (a *App) progress(p float64, f string, v ...any) {
	a.mu.Lock()
	a.prog, a.progTxt = p, fmt.Sprintf(f, v...)
	a.notify()
	a.mu.Unlock()
}

// kerne: Rechenfaeden; auf groesseren Prozessoren bleibt ein Kern fuer eine fluessige Bedienung frei
func kerne() int {
	n := runtime.NumCPU()
	if n >= 4 {
		n--
	}
	return n
}

func (a *App) tmpFile(s string) string { return filepath.Join(a.tmp, s) }

func (a *App) lights() []*Frame {
	a.mu.Lock()
	defer a.mu.Unlock()
	var o []*Frame
	for _, f := range a.Frames {
		if f.Type == "light" && f.On {
			o = append(o, f)
		}
	}
	return o
}

// workers: wie viele Bilder gleichzeitig in den Speicher passen
func (a *App) workers(px int, planes float64) int {
	return clampi(int(a.Set.MemGB*.6*1e9/(float64(px)*4*planes)), 1, kerne())
}

func each(ctx context.Context, n, k int, f func(i int) error) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	i := 0
	for ; k > 0; k-- {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if i >= n || first != nil || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				j := i
				i++
				mu.Unlock()
				err := func() (e error) {
					defer func() {
						if r := recover(); r != nil {
							e = fmt.Errorf("interner Fehler: %v", r)
						}
					}()
					return f(j)
				}()
				if err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	if first != nil {
		return first
	}
	return ctx.Err()
}

func (a *App) overrideCFA(im *Image) {
	switch a.Set.Bayer {
	case "auto":
	case "mono":
		im.CFA = nil
	default:
		if len(im.P) == 1 {
			im.CFA = bayer(a.Set.Bayer)
		}
	}
}

// ---------- Master ----------
type master struct {
	im     *Image
	f      *Frame
	n      int
	sess   int
	exp    float64
	filter string
	temp   float64
}

func (a *App) groupFrames(typ string) [][]*Frame {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := map[string][]*Frame{}
	for _, f := range a.Frames {
		if f.Type != typ || !f.On || f.Err != "" {
			continue
		}
		k := fmt.Sprintf("%05d|%dx%d", f.Session, f.W, f.H)
		if typ == "dark" {
			k += fmt.Sprintf("|%010.3f|%g", f.Exp, f.ISO)
		}
		if typ == "flat" {
			k += "|" + f.Filter
		}
		m[k] = append(m[k], f)
	}
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var o [][]*Frame
	for _, k := range ks {
		o = append(o, m[k])
	}
	return o
}

func (a *App) buildMaster(ctx context.Context, fs []*Frame, typ string, sub *Image) (*Image, error) {
	prep := func(f *Frame) (*Image, error) {
		im, err := loadImage(f.Path, false)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f.Path), err)
		}
		a.overrideCFA(im)
		if typ == "flat" {
			if !f.Master {
				subImg(im, sub)
			}
			all, _ := medMad(im.P[0], 200000)
			if all <= 1e-5 {
				return nil, fmt.Errorf("%s: Flat ist praktisch schwarz", filepath.Base(f.Path))
			}
			for _, p := range im.P {
				for i := range p {
					p[i] *= float32(.5 / all)
				}
			}
		}
		return im, nil
	}
	if len(fs) == 1 {
		return prep(fs[0])
	}
	st := make([]*Store, len(fs))
	defer func() {
		for _, s := range st {
			if s != nil {
				os.Remove(s.Path)
			}
		}
	}()
	var meta Meta
	err := each(ctx, len(fs), a.workers(fs[0].W*fs[0].H, 3), func(i int) error {
		im, err := prep(fs[i])
		if err != nil {
			return err
		}
		if im.W != fs[0].W || im.H != fs[0].H || len(im.P) != fs[0].C {
			return fmt.Errorf("%s hat eine andere Bildgröße", filepath.Base(fs[i].Path))
		}
		if i == 0 {
			meta = im.Meta
		}
		st[i], err = writeStore(a.tmpFile(fmt.Sprintf("m_%d.tmp", fs[i].ID)), im, im.Meta.Float)
		return err
	})
	if err != nil {
		return nil, err
	}
	s0 := st[0]
	out := newImage(s0.W, s0.H, s0.C)
	out.CFA, out.Meta = s0.CFA, meta
	rows := clampi(int(a.Set.MemGB*.4e9/float64(len(st)*s0.W*4)), 8, s0.H)
	rej := rejector{mode: "winsor", lo: 3, hi: 3, iter: 3}
	med := len(st) < 8
	bufs := make([][]float32, len(st))
	for i := range bufs {
		bufs[i] = make([]float32, rows*s0.W)
	}
	for c := 0; c < s0.C; c++ {
		for y := 0; y < s0.H; y += rows {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			n := min(rows, s0.H-y)
			if err := each(ctx, len(st), kerne(), func(i int) error {
				f, e := os.Open(st[i].Path)
				if e != nil {
					return e
				}
				defer f.Close()
				return st[i].readRows(f, c, y, n, bufs[i])
			}); err != nil {
				return nil, err
			}
			pfor(n*s0.W, func(p, q int) {
				v, sc := make([]float32, len(st)), make([]float32, len(st))
				for i := p; i < q; i++ {
					k := 0
					for _, b := range bufs {
						if x := b[i]; x == x {
							v[k] = x
							k++
						}
					}
					if k == 0 {
						continue
					}
					if med {
						copy(sc, v[:k])
						out.P[c][y*s0.W+i] = median32(sc[:k])
						continue
					}
					l, h := rej.bounds(v[:k], sc)
					var sm float64
					m := 0
					for _, x := range v[:k] {
						if x >= l && x <= h {
							sm += float64(x)
							m++
						}
					}
					out.P[c][y*s0.W+i] = float32(sm / float64(max(1, m)))
				}
			})
		}
	}
	return out, nil
}

func subImg(im, m *Image) {
	if m == nil {
		return
	}
	for c := range im.P {
		p, q := im.P[c], m.P[min(c, len(m.P)-1)]
		pfor(len(p), func(a, b int) {
			for i := a; i < b; i++ {
				p[i] -= q[i]
			}
		})
	}
}

// normFlat: je Filterfarbe auf Median 1 bringen, damit das Flat keine Farbe veraendert
func normFlat(im *Image) {
	if im.CFA == nil {
		for _, p := range im.P {
			m, _ := medMad(p, 400000)
			for i := range p {
				p[i] = max(p[i]/float32(max(m, 1e-9)), .02)
			}
		}
		return
	}
	var s [3][]float32
	p := im.P[0]
	for y := 0; y < im.H; y += 3 {
		for x := y % 5; x < im.W; x += 5 {
			c := im.CFA.at(x, y)
			s[c] = append(s[c], p[y*im.W+x])
		}
	}
	var k [3]float32
	for c := range s {
		k[c] = 1 / max(median32(s[c]), 1e-9)
	}
	for y := 0; y < im.H; y++ {
		for x := 0; x < im.W; x++ {
			i := y*im.W + x
			p[i] = max(p[i]*k[im.CFA.at(x, y)], .02)
		}
	}
}

func pickMaster(ms []*master, f *Frame) *master {
	var best *master
	bs := math.Inf(1)
	for _, m := range ms {
		if m.im.W != f.W || m.im.H != f.H || len(m.im.P) != f.C && len(m.im.P) != 1 {
			continue
		}
		if m.sess != 0 && f.Session != 0 && m.sess != f.Session {
			continue
		}
		s := 0.0
		if m.sess != f.Session {
			s += .5
		}
		if m.f.Type == "flat" && m.filter != f.Filter {
			if m.filter != "" && f.Filter != "" {
				continue
			}
			s++
		}
		if m.f.Type == "dark" {
			if m.exp > 0 && f.Exp > 0 {
				s += 10 * math.Abs(math.Log(m.exp/f.Exp))
			}
			if m.f.ISO != f.ISO {
				s += 5
			}
		}
		if s < bs {
			best, bs = m, s
		}
	}
	return best
}

func (a *App) stepCalibrate(ctx context.Context) error {
	ls := a.lights()
	if len(ls) == 0 {
		return errors.New("Keine Lights geladen. Füge zuerst Aufnahmen hinzu.")
	}
	// Schluessel: aendert sich etwas Relevantes, wird neu gerechnet
	key := fmt.Sprintf("%s|%v|%v|%v|%v|%v|", a.Set.Bayer, a.Set.DarkOpt, a.Set.Cosmetic, a.Set.HotK, a.Set.StarK, a.Set.MaxStars)
	a.mu.Lock()
	for _, f := range a.Frames {
		if f.Type != "light" && f.On {
			key += fmt.Sprintf("%d:%s:%d,", f.ID, f.Type, f.Session)
		}
	}
	a.mu.Unlock()
	var todo []*Frame
	for _, f := range ls {
		if f.cal == nil || f.calKey != key+fmt.Sprint(f.Session) {
			todo = append(todo, f)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	ms := map[string][]*master{}
	for _, typ := range []string{"bias", "darkflat", "dark", "flat"} {
		for _, g := range a.groupFrames(typ) {
			label := map[string]string{"bias": "Bias", "dark": "Dark", "flat": "Flat", "darkflat": "Dark-Flat"}[typ]
			a.progress(0, "Master-%s aus %d Bildern", label, len(g))
			var sub *Image
			if typ == "flat" {
				if m := pickMaster(ms["darkflat"], g[0]); m != nil {
					sub = m.im
				} else if m := pickMaster(ms["bias"], g[0]); m != nil {
					sub = m.im
				} else if len(g) > 1 {
					a.logf("warn", "Für die Flats gibt es weder Dark-Flats noch Bias; die Korrektur ist dadurch etwas ungenauer.")
				}
			}
			im, err := a.buildMaster(ctx, g, typ, sub)
			if err != nil {
				return err
			}
			if typ == "flat" {
				normFlat(im)
			}
			m := &master{im: im, f: g[0], n: len(g), sess: g[0].Session, exp: g[0].Exp, filter: g[0].Filter}
			ms[typ] = append(ms[typ], m)
			a.logf("ok", "Master-%s fertig (%d Bilder, Session %s, %gs)", label, len(g), sessName(m.sess), m.exp)
			if a.Set.SaveMasters && len(g) > 1 && a.Set.OutDir != "" {
				d := filepath.Join(a.Set.OutDir, "Master")
				if err := os.MkdirAll(d, 0o755); err != nil {
					return fmt.Errorf("Ausgabeordner nicht beschreibbar: %w", err)
				}
				n := fmt.Sprintf("Master-%s_S%d_%gs%s.fits", label, m.sess, m.exp, safeSuffix(m.filter))
				if err := saveFITS(filepath.Join(d, n), im, 32, map[string]string{"IMAGETYP": "Master " + label}); err != nil {
					return err
				}
			}
		}
	}
	a.live.neu(len(todo), "kal")
	var mu sync.Mutex
	done := 0
	warned := map[string]bool{}
	bad := map[*master][]int32{}
	badOf := func(d, fl *master) []int32 {
		mu.Lock()
		defer mu.Unlock()
		var o []int32
		for _, m := range []*master{d, fl} {
			if m == nil {
				continue
			}
			if _, ok := bad[m]; !ok {
				bad[m] = badPixels(m.im, m.f.Type == "flat", a.Set.HotK)
				a.logf("info", "%d defekte Pixel aus Master-%s erkannt", len(bad[m]), m.f.Type)
			}
			o = append(o, bad[m]...)
		}
		return o
	}
	err := each(ctx, len(todo), a.workers(todo[0].W*todo[0].H, 5), func(i int) error {
		f := todo[i]
		im, err := loadImage(f.Path, false)
		if err != nil {
			a.mu.Lock()
			f.Err = err.Error()
			f.cal = nil
			a.mu.Unlock()
			a.logf("fehler", "%s: %v", filepath.Base(f.Path), err)
			return nil
		}
		a.overrideCFA(im)
		if im.Meta.Float {
			zeroToNaN(im)
		}
		sat := satLevel(im)
		darkK := 0.0
		dk, fl := pickMaster(ms["dark"], f), pickMaster(ms["flat"], f)
		warn := func(s string) {
			mu.Lock()
			w := warned[s]
			warned[s] = true
			mu.Unlock()
			if !w {
				a.logf("warn", "%s", s)
			}
		}
		if bi := pickMaster(ms["bias"], f); dk != nil && a.Set.DarkOpt && bi != nil {
			// Dunkelstrom getrennt vom Bias an Temperatur und Belichtung anpassen
			darkK = darkFactor(im, dk.im, bi.im)
			subScaledDark(im, dk.im, bi.im, float32(darkK))
			if darkK < .05 || darkK > 3.9 {
				warn("Das Dark passt schlecht zu den Lights, der Dunkelstromfaktor liegt am Rand des erlaubten Bereichs")
			}
		} else if dk != nil {
			if a.Set.DarkOpt {
				warn("Zum Anpassen der Darks werden auch Bias-Bilder gebraucht; die Darks werden unverändert abgezogen")
			}
			subImg(im, dk.im)
			if !a.Set.DarkOpt && dk.exp > 0 && f.Exp > 0 && math.Abs(dk.exp/f.Exp-1) > .1 {
				warn(fmt.Sprintf("Darks mit %gs passen nicht zu Lights mit %gs Belichtung", dk.exp, f.Exp))
			}
		} else if m := pickMaster(ms["bias"], f); m != nil {
			subImg(im, m.im)
		}
		if len(ms["dark"]) > 0 && dk == nil {
			warn("Darks haben eine andere Bildgröße oder Session als die Lights und werden nicht benutzt")
		}
		if len(ms["flat"]) > 0 && fl == nil {
			warn("Flats passen nicht zu den Lights (Bildgröße, Filter oder Session) und werden nicht benutzt")
		}
		if fl != nil {
			for c, p := range im.P {
				q := fl.im.P[min(c, len(fl.im.P)-1)]
				pfor(len(p), func(a, b int) {
					for i := a; i < b; i++ {
						p[i] /= q[i]
					}
				})
			}
		}
		if len(im.P) == 1 {
			fixBad(im, badOf(dk, fl))
			if a.Set.Cosmetic {
				cosmetic(im)
			}
		}
		if im.CFA != nil && len(im.P) == 1 {
			a.live.zeige(debayer(half2(im), "bilinear"), done+1)
		} else {
			a.live.zeige(im, done+1)
		}
		info := findStars(luma(im), im.W, im.H, a.Set.StarK, a.Set.MaxStars)
		st, err := writeStore(a.tmpFile(fmt.Sprintf("c_%d.tmp", f.ID)), im, im.Meta.Float)
		if err != nil {
			return fmt.Errorf("Zwischenspeicher: %w", err)
		}
		a.mu.Lock()
		f.cal, f.calKey, f.Err = st, key+fmt.Sprint(f.Session), ""
		f.stars, f.Stars, f.FWHM, f.Ecc, f.BG, f.Noise = info.Stars, info.Count, info.FWHM, info.Ecc, info.BG, info.Noise
		f.match, f.warp, f.regKey, f.Reg = nil, nil, "", ""
		f.C = len(im.P)
		f.sat, f.DarkK = sat, darkK
		f.Bayer = im.CFA.String()
		done++
		d := done
		a.mu.Unlock()
		a.progress(float64(d)/float64(len(todo)), "Kalibrieren und Sterne messen: %d von %d", d, len(todo))
		return nil
	})
	if err != nil {
		return err
	}
	a.score()
	n := 0
	for _, f := range a.lights() {
		if f.cal != nil {
			n++
		}
	}
	if n == 0 {
		return errors.New("Kein einziges Light konnte gelesen werden.")
	}
	a.logf("ok", "%d Lights kalibriert und vermessen", n)
	return nil
}

// satLevel findet den Saettigungswert, falls das Bild ueberhaupt ausgebrannte Stellen hat
func satLevel(im *Image) float32 {
	var mx float32
	for _, p := range im.P {
		for _, v := range p {
			if v > mx {
				mx = v
			}
		}
	}
	n := 0
	for _, p := range im.P {
		for _, v := range p {
			if v > mx*.995 {
				n++
			}
		}
	}
	if n < 4 || mx < .02 {
		return 0
	}
	return mx * .88
}

// darkFactor schaetzt aus den heissen Pixeln, wie stark der Dunkelstrom abgezogen werden muss
func darkFactor(im, dark, bias *Image) float64 {
	st := cstep(im)
	p, d, b := im.P[0], dark.P[0], bias.P[0]
	w, h := im.W, im.H
	cur := func(i int) float32 { return d[i] - b[i] }
	var s []float32
	hp := make([]float32, 0, len(p)/st+1)
	for y := 0; y < h; y += 3 {
		for x := st; x < w-st; x += 2 {
			i := y*w + x
			hp = append(hp, cur(i)-(cur(i-st)+cur(i+st))/2)
		}
	}
	_, sd := medMad(hp, 500000)
	t := float32(math.Max(10*sd, 1e-5))
	for y := 0; y < h; y++ {
		for x := st; x < w-st; x++ {
			i := y*w + x
			dh := cur(i) - (cur(i-st)+cur(i+st))/2
			if dh > t && p[i] < .8 {
				s = append(s, ((p[i]-b[i])-((p[i-st]-b[i-st])+(p[i+st]-b[i+st]))/2)/dh)
			}
		}
	}
	if len(s) < 50 {
		return 1
	}
	return clampf(float64(median32(s)), 0, 4)
}
func subScaledDark(im, dark, bias *Image, k float32) {
	for c := range im.P {
		p, d, b := im.P[c], dark.P[min(c, len(dark.P)-1)], bias.P[min(c, len(bias.P)-1)]
		pfor(len(p), func(x, y int) {
			for i := x; i < y; i++ {
				p[i] -= b[i] + k*(d[i]-b[i])
			}
		})
	}
}

func sessName(s int) string {
	if s == 0 {
		return "alle"
	}
	return fmt.Sprint(s)
}
func safeSuffix(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r > 127 {
			return r
		}
		return '_'
	}, strings.TrimSpace(s))
	if s != "" {
		s = "_" + s
	}
	return s
}

func zeroToNaN(im *Image) {
	for i := range im.P[0] {
		z := true
		for _, p := range im.P {
			if p[i] != 0 {
				z = false
			}
		}
		if z {
			for _, p := range im.P {
				p[i] = nan32
			}
		}
	}
}

func (a *App) score() {
	a.mu.Lock()
	defer a.mu.Unlock()
	var mx float64
	for _, f := range a.Frames {
		if f.Type == "light" && f.cal != nil {
			f.Score = 0
			if f.FWHM > 0 {
				// viele Sterne, scharf, rund, rauscharm
				f.Score = math.Sqrt(float64(f.Stars)+1) * (1 - .6*f.Ecc*f.Ecc) / (f.FWHM * f.FWHM) / math.Max(f.Noise, 1e-7)
			}
			mx = math.Max(mx, f.Score)
		}
	}
	if mx > 0 {
		for _, f := range a.Frames {
			f.Score = f.Score / mx * 100
		}
	}
	a.notify()
}

// badPixels liefert Indizes auffaelliger Pixel im Master
func badPixels(m *Image, flat bool, k float64) []int32 {
	if len(m.P) != 1 {
		return nil
	}
	var o []int32
	p := m.P[0]
	if flat {
		for i, v := range p {
			if v < .3 {
				o = append(o, int32(i))
			}
		}
	} else {
		med, mad := medMad(p, 1000000)
		t := float32(med + k*math.Max(mad, 1.0/65535))
		for i, v := range p {
			if v > t {
				o = append(o, int32(i))
			}
		}
	}
	if len(o) > len(p)/20 {
		return nil // kein Defekt, sondern Struktur
	}
	return o
}

func cstep(im *Image) int {
	if im.CFA == nil {
		return 1
	}
	return im.CFA.N
}
func fixBad(im *Image, bad []int32) {
	if len(bad) == 0 {
		return
	}
	isb := make([]bool, im.W*im.H)
	for _, i := range bad {
		isb[i] = true
	}
	p, st := im.P[0], cstep(im)
	new := make([]float32, len(bad))
	for n, i := range bad {
		x, y := int(i)%im.W, int(i)/im.W
		var v []float32
		for r := 1; r <= 3 && len(v) < 3; r++ {
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					xx, yy := x+dx*st, y+dy*st
					if xx < 0 || yy < 0 || xx >= im.W || yy >= im.H || isb[yy*im.W+xx] {
						continue
					}
					v = append(v, p[yy*im.W+xx])
				}
			}
		}
		new[n] = p[i]
		if len(v) > 0 {
			new[n] = median32(v)
		}
	}
	for n, i := range bad {
		p[i] = new[n]
	}
}

// cosmetic entfernt einzelne heisse/kalte Pixel, ohne Sterne anzutasten
func cosmetic(im *Image) {
	st := cstep(im)
	if st == 6 {
		return
	}
	w, h := im.W, im.H
	s := append([]float32(nil), im.P[0]...)
	_, _, _, sg := bgMesh(s, w, h, 64)
	gw := (w + 63) / 64
	pfor(h-2*st, func(a, b int) {
		var r [8]float32
		for y := a + st; y < b+st; y++ {
			for x := st; x < w-st; x++ {
				i := y*w + x
				v := s[i]
				d := st * w
				r = [8]float32{s[i-st], s[i+st], s[i-d], s[i+d], s[i-d-st], s[i-d+st], s[i+d-st], s[i+d+st]}
				mx, mn := max(r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7]), min(r[0], r[1], r[2], r[3], r[4], r[5], r[6], r[7])
				if v <= mx && v >= mn {
					continue
				}
				m := median32(r[:])
				t := 10 * max(sg[(y/64)*gw+x/64], 1e-6)
				if v-m > t && (mx-m) < .2*(v-m) {
					if st == 2 {
						// direkte Nachbarn (andere Farbe) muessen ebenfalls dunkel sein, sonst ist es ein Stern
						bg := (s[i-3] + s[i+3] + s[i-3*w*b2i(y >= 3)] + s[i+3*w*b2i(y < h-3)]) / 4
						if x < 3 || x >= w-3 || y < 3 || y >= h-3 {
							continue
						}
						nb := (s[i-1]+s[i+1]+s[i-w]+s[i+w])/4 - bg
						if nb > .12*(v-m) {
							continue
						}
					}
					im.P[0][i] = m
				} else if m-v > t && (m-mn) < .3*(m-v) {
					im.P[0][i] = m
				}
			}
		}
	})
}
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- Registrierung ----------
func (a *App) stepRegister(ctx context.Context) error {
	ls := a.usable()
	if len(ls) == 0 {
		return errors.New("Keine kalibrierten Lights vorhanden.")
	}
	ref := ls[0]
	for _, f := range ls {
		if f.Score > ref.Score {
			ref = f
		}
	}
	for _, f := range ls {
		if f.ID == a.Set.RefID {
			ref = f
		}
	}
	key := fmt.Sprintf("%d|%s|%s|%v|", ref.ID, a.Set.RegMode, a.Set.Model, a.Set.KeepPct)
	for _, f := range ls {
		key += fmt.Sprint(f.ID, f.calKey == ref.calKey, ",")
	}
	a.refID = ref.ID
	same := true
	for _, f := range ls {
		if f.regKey != key || f.Reg == "" {
			same = false
		}
	}
	if same {
		return nil
	}
	set := func(f *Frame, m *Match, st string) {
		a.mu.Lock()
		f.match, f.Reg, f.warp, f.regKey = m, st, nil, key
		f.RMS, f.NMatch, f.Rot = 0, 0, 0
		if m != nil {
			f.RMS, f.NMatch, f.Rot = m.RMS, len(m.Pairs), m.Rot
		}
		a.notify()
		a.mu.Unlock()
	}
	set(ref, &Match{Fwd: identity(), Inv: identity(), FluxR: 1, Sc: 1}, "ref")
	if a.Set.RegMode == "none" {
		for _, f := range ls {
			if f != ref {
				set(f, &Match{Fwd: identity(), Inv: identity(), FluxR: 1, Sc: 1}, "ok")
			}
		}
		return nil
	}
	if len(ref.stars) < 6 {
		return fmt.Errorf("Im Referenzbild wurden nur %d Sterne gefunden. Senke die Sternschwelle oder wähle eine andere Referenz.", len(ref.stars))
	}
	// gemeinsamer Sternkatalog waechst mit jedem Bild: so entstehen auch Mosaike
	cat := append([]Star(nil), ref.stars...)
	todo := []*Frame{}
	for _, f := range ls {
		if f != ref {
			todo = append(todo, f)
		}
	}
	total := len(todo)
	for round := 0; len(todo) > 0; round++ {
		ok := make([]*Match, len(todo))
		var n int
		var mu sync.Mutex
		if err := each(ctx, len(todo), kerne(), func(i int) error {
			f := todo[i]
			ok[i] = matchStars(cat, f.stars, f.cal.W, f.cal.H, a.Set.Model)
			mu.Lock()
			n++
			k := n
			mu.Unlock()
			a.progress(float64(total-len(todo)+k)/float64(total), "Registrieren: %d von %d (Durchgang %d)", k, len(todo), round+1)
			return nil
		}); err != nil {
			return err
		}
		var rest []*Frame
		byFlux := func() { sort.Slice(cat, func(i, j int) bool { return cat[i].Flux > cat[j].Flux }) }
		for i, f := range todo {
			if ok[i] == nil {
				rest = append(rest, f)
				continue
			}
			// Bei kleiner Ueberlappung (Mosaik) nochmals an den inzwischen gewachsenen Katalog anpassen,
			// damit alle Bilder desselben Felds genau aufeinander liegen
			if len(ok[i].Pairs)*2 < len(f.stars) {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				byFlux()
				if m := matchStars(cat, f.stars, f.cal.W, f.cal.H, a.Set.Model); m != nil {
					ok[i] = m
				}
			}
			set(f, ok[i], "ok")
			if len(ok[i].Pairs)*10 > len(f.stars)*9 {
				continue
			}
			g := newGrid(cat, 16)
			for _, s := range f.stars {
				x, y := ok[i].Fwd.at(s.X, s.Y)
				if g.near(x, y, 6) < 0 {
					cat = append(cat, Star{X: x, Y: y, Flux: s.Flux * ok[i].FluxR})
				}
			}
		}
		if len(rest) == len(todo) {
			break
		}
		byFlux()
		todo = rest
	}
	// gemeinsame Feinausrichtung: Sternorte ueber alle Bilder mitteln und jedes Bild neu anpassen
	var reg []*Frame
	for _, f := range ls {
		if f != ref && f.match != nil && f.Reg == "ok" {
			reg = append(reg, f)
		}
	}
	for it := 0; it < 6 && len(reg) > 1; it++ {
		a.progress(-1, "Feinausrichtung %d von 6", it+1)
		cat = meanCatalog(ref, reg)
		if err := each(ctx, len(reg), kerne(), func(i int) error {
			f := reg[i]
			if m := refine(cat, f.stars, f.cal.W, f.cal.H, a.Set.Model, f.match.Inv, true); m != nil && len(m.Pairs)*10 >= f.NMatch*7 {
				set(f, m, "ok")
			}
			return nil
		}); err != nil {
			return err
		}
	}
	for _, f := range todo {
		set(f, nil, "fehler")
		a.logf("warn", "%s konnte nicht registriert werden (%d Sterne) und wird ausgelassen", filepath.Base(f.Path), f.Stars)
	}
	a.logf("ok", "%d von %d Lights registriert, Referenz: %s", total-len(todo)+1, total+1, filepath.Base(ref.Path))
	return nil
}

// meanCatalog mittelt die Sternorte aller registrierten Bilder; Sterne des Referenzbilds bleiben fest
func meanCatalog(ref *Frame, reg []*Frame) []Star {
	type acc struct {
		x, y, n float64
		fx      bool
	}
	cat := append([]Star(nil), ref.stars...)
	ac := make([]acc, len(cat))
	for i := range ac {
		ac[i].fx = true
	}
	g := newGrid(cat, 16)
	for _, f := range reg {
		for _, s := range f.stars {
			x, y := f.match.Fwd.at(s.X, s.Y)
			j := g.near(x, y, 4)
			if j < 0 {
				if g.near(x, y, 8) >= 0 {
					continue
				}
				j = len(g.s)
				g.s = append(g.s, Star{X: x, Y: y, Flux: s.Flux * f.match.FluxR})
				k := [2]int32{int32(math.Floor(x / 16)), int32(math.Floor(y / 16))}
				g.m[k] = append(g.m[k], int32(j))
				ac = append(ac, acc{})
			}
			ac[j].x += x
			ac[j].y += y
			ac[j].n++
		}
	}
	out := g.s
	for i := range out {
		if !ac[i].fx && ac[i].n > 0 {
			out[i].X, out[i].Y = ac[i].x/ac[i].n, ac[i].y/ac[i].n
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Flux > out[j].Flux })
	return out
}

// usable: aktive, gelesene Lights nach Qualitaetsauswahl
func (a *App) usable() []*Frame {
	var o []*Frame
	for _, f := range a.lights() {
		if f.cal != nil && f.Err == "" {
			o = append(o, f)
		}
	}
	if a.Set.KeepPct < 100 && len(o) > 2 {
		s := append([]*Frame(nil), o...)
		sort.Slice(s, func(i, j int) bool { return s[i].Score > s[j].Score })
		s = s[:max(2, int(math.Ceil(float64(len(s))*a.Set.KeepPct/100)))]
		var q []*Frame
		for _, f := range o {
			if slices.Contains(s, f) || f.ID == a.Set.RefID {
				q = append(q, f)
			}
		}
		o = q
	}
	return o
}
