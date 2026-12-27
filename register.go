// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"math"
	"sort"
)

// Model bildet Punkte ab: projektiv (Kind 0) oder Polynom der Ordnung Kind (1..3)
type Model struct {
	Kind       int
	Cx, Cy, S  float64
	H          [9]float64
	Ax, Ay     []float64
	Ox, Oy, Os float64 // Zielnormierung (projektiv)
	DX, DY     float64 // Verschiebung der Eingabe (Komet)
}

func (m *Model) at(x, y float64) (float64, float64) {
	u, v := (x+m.DX-m.Cx)*m.S, (y+m.DY-m.Cy)*m.S
	if m.Kind == 0 {
		h := &m.H
		d := h[6]*u + h[7]*v + h[8]
		if d < 1e-6 {
			return -1e9, -1e9
		}
		return (h[0]*u+h[1]*v+h[2])/d*m.Os + m.Ox, (h[3]*u+h[4]*v+h[5])/d*m.Os + m.Oy
	}
	var b [10]float64
	n := polyBasis(m.Kind, u, v, b[:])
	var a, c float64
	for i := 0; i < n; i++ {
		a += m.Ax[i] * b[i]
		c += m.Ay[i] * b[i]
	}
	return a, c
}
func identity() *Model {
	return &Model{S: 1, Os: 1, H: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}}
}
func polyBasis(ord int, u, v float64, b []float64) int {
	k := 0
	for i := 0; i <= ord; i++ {
		for j := 0; j <= i; j++ {
			b[k] = ipow(u, i-j) * ipow(v, j)
			k++
		}
	}
	return k
}
func ipow(x float64, n int) float64 {
	r := 1.0
	for ; n > 0; n-- {
		r *= x
	}
	return r
}

type pair struct{ ax, ay, bx, by float64 } // a -> b

func normOf(p []pair, b bool) (cx, cy, s float64) {
	for _, q := range p {
		if b {
			cx += q.bx
			cy += q.by
		} else {
			cx += q.ax
			cy += q.ay
		}
	}
	n := float64(len(p))
	cx, cy = cx/n, cy/n
	for _, q := range p {
		x, y := q.ax, q.ay
		if b {
			x, y = q.bx, q.by
		}
		s += math.Hypot(x-cx, y-cy)
	}
	return cx, cy, math.Max(s/n, 1e-6)
}

// fitModel: "sim","aff","hom","p2","p3"
func fitModel(p []pair, kind string) *Model {
	need := map[string]int{"sim": 2, "aff": 3, "hom": 4, "p2": 6, "p3": 10}[kind]
	if len(p) < need {
		return nil
	}
	cx, cy, sa := normOf(p, false)
	ox, oy, so := normOf(p, true)
	m := &Model{Cx: cx, Cy: cy, S: 1 / sa, Ox: ox, Oy: oy, Os: so}
	switch kind {
	case "sim":
		var a, b, d, tx, ty float64
		// durch Schwerpunktnormierung sind die Translationen null
		for _, q := range p {
			u, v := (q.ax-cx)/sa, (q.ay-cy)/sa
			X, Y := (q.bx-ox)/so, (q.by-oy)/so
			a += u*X + v*Y
			b += u*Y - v*X
			d += u*u + v*v
			tx += X
			ty += Y
		}
		a, b = a/d, b/d
		m.H = [9]float64{a, -b, 0, b, a, 0, 0, 0, 1}
		return m
	case "hom":
		A := mat(8)
		B := make([]float64, 8)
		add := func(r [8]float64, t float64) {
			for i := range r {
				for j := range r {
					A[i][j] += r[i] * r[j]
				}
				B[i] += r[i] * t
			}
		}
		for _, q := range p {
			u, v := (q.ax-cx)/sa, (q.ay-cy)/sa
			X, Y := (q.bx-ox)/so, (q.by-oy)/so
			add([8]float64{u, v, 1, 0, 0, 0, -u * X, -v * X}, X)
			add([8]float64{0, 0, 0, u, v, 1, -u * Y, -v * Y}, Y)
		}
		x, ok := solve(A, B)
		if !ok {
			return nil
		}
		copy(m.H[:], x)
		m.H[8] = 1
		return m
	}
	ord := map[string]int{"aff": 1, "p2": 2, "p3": 3}[kind]
	n := (ord + 1) * (ord + 2) / 2
	A, A2 := mat(n), mat(n)
	bx, by := make([]float64, n), make([]float64, n)
	bs := make([]float64, 10)
	for _, q := range p {
		polyBasis(ord, (q.ax-cx)/sa, (q.ay-cy)/sa, bs)
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				A[i][j] += bs[i] * bs[j]
				A2[i][j] = A[i][j]
			}
			bx[i] += bs[i] * q.bx
			by[i] += bs[i] * q.by
		}
	}
	for i := range A {
		copy(A2[i], A[i])
	}
	var ok1, ok2 bool
	m.Kind = ord
	m.Ax, ok1 = solve(A, bx)
	m.Ay, ok2 = solve(A2, by)
	if !ok1 || !ok2 {
		return nil
	}
	return m
}

// ---- Sternabgleich ----
type tri struct {
	r1, r2 float64
	i      [3]int
	cw     bool
}

func triangles(s []Star) []tri {
	seen := map[[3]int]bool{}
	var out []tri
	const K = 6
	for i := range s {
		type nb struct {
			d float64
			j int
		}
		ns := make([]nb, 0, len(s))
		for j := range s {
			if j != i {
				ns = append(ns, nb{math.Hypot(s[i].X-s[j].X, s[i].Y-s[j].Y), j})
			}
		}
		sort.Slice(ns, func(a, b int) bool { return ns[a].d < ns[b].d })
		k := min(K, len(ns))
		for a := 0; a < k; a++ {
			for b := a + 1; b < k; b++ {
				t := [3]int{i, ns[a].j, ns[b].j}
				key := t
				sort.Ints(key[:])
				if seen[key] {
					continue
				}
				seen[key] = true
				d := func(p, q int) float64 { return math.Hypot(s[p].X-s[q].X, s[p].Y-s[q].Y) }
				// Ecke k liegt der Seite k gegenueber; nach Seitenlaenge ordnen
				L := [3]float64{d(t[1], t[2]), d(t[0], t[2]), d(t[0], t[1])}
				id := [3]int{0, 1, 2}
				sort.Slice(id[:], func(a, b int) bool { return L[id[a]] > L[id[b]] })
				l0, l1, l2 := L[id[0]], L[id[1]], L[id[2]]
				if l2 < 8 || l2/l0 < .1 || (l0-l1)/l0 < .01 || (l1-l2)/l0 < .01 {
					continue
				}
				q := tri{r1: l1 / l0, r2: l2 / l0, i: [3]int{t[id[0]], t[id[1]], t[id[2]]}}
				A, B, C := s[q.i[0]], s[q.i[1]], s[q.i[2]]
				q.cw = (B.X-A.X)*(C.Y-A.Y)-(B.Y-A.Y)*(C.X-A.X) > 0
				out = append(out, q)
			}
		}
	}
	return out
}

type grid struct {
	c float64
	m map[[2]int32][]int32
	s []Star
}

func newGrid(s []Star, c float64) *grid {
	g := &grid{c, map[[2]int32][]int32{}, s}
	for i, t := range s {
		k := [2]int32{int32(math.Floor(t.X / c)), int32(math.Floor(t.Y / c))}
		g.m[k] = append(g.m[k], int32(i))
	}
	return g
}
func (g *grid) near(x, y, r float64) int {
	kx, ky := int32(math.Floor(x/g.c)), int32(math.Floor(y/g.c))
	best, bi := r*r, -1
	for dy := int32(-1); dy <= 1; dy++ {
		for dx := int32(-1); dx <= 1; dx++ {
			for _, i := range g.m[[2]int32{kx + dx, ky + dy}] {
				a, b := g.s[i].X-x, g.s[i].Y-y
				if d := a*a + b*b; d < best {
					best, bi = d, int(i)
				}
			}
		}
	}
	return bi
}

// spread waehlt helle Sterne gleichmaessig ueber die Flaeche verteilt (cell in px, n je Zelle)
func spread(s []Star, cell float64, n int) []Star {
	cnt := map[[2]int]int{}
	var o []Star
	for _, t := range s {
		k := [2]int{int(math.Floor(t.X / cell)), int(math.Floor(t.Y / cell))}
		if cnt[k] < n {
			cnt[k]++
			o = append(o, t)
		}
	}
	return o
}

type Match struct {
	Pairs    []pair // Referenz -> Bild
	FluxR    float64
	RMS      float64
	Fwd, Inv *Model // Fwd: Bild->Referenz, Inv: Referenz->Bild
	Rot, Sc  float64
}

// matchStars: cat (Referenzkoordinaten, nach Helligkeit sortiert) gegen img
func matchStars(cat, img []Star, w, h int, kind string) *Match {
	if len(img) < 6 || len(cat) < 6 {
		return nil
	}
	type hyp struct{ a, b, tx, ty float64 } // Referenz -> Bild
	gT := newGrid(img, 4)
	var best hyp
	bestN, bestChk := 0, 1
	// mehrere Suchdichten: robust, wenn sich die Tiefe der Aufnahmen unterscheidet
	for _, per := range []int{8, 20, 45} {
		cell := math.Sqrt(float64(w*h) / 8)
		si, sc := spread(img, cell, per), spread(cat, cell, per)
		ti, tc := triangles(si), triangles(sc)
		const tol = .004
		idx := map[[2]int][]int{}
		for i, t := range ti {
			k := [2]int{int(t.r1 / tol), int(t.r2 / tol)}
			idx[k] = append(idx[k], i)
		}
		// Votum ueber Skala/Winkel, damit nur stimmige Hypothesen geprueft werden
		var hs []hyp
		vote := map[[2]int]int{}
		keyOf := func(q hyp) [2]int {
			return [2]int{int(math.Round(math.Log(math.Hypot(q.a, q.b)) * 40)), int(math.Round(math.Atan2(q.b, q.a) * 40))}
		}
		for _, t := range tc {
			kx, ky := int(t.r1/tol), int(t.r2/tol)
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					for _, j := range idx[[2]int{kx + dx, ky + dy}] {
						q := ti[j]
						if q.cw != t.cw || math.Abs(q.r1-t.r1) > tol || math.Abs(q.r2-t.r2) > tol {
							continue
						}
						A, B := sc[t.i[1]], sc[t.i[2]] // laengste Seite
						C, D := si[q.i[1]], si[q.i[2]]
						ux, uy, vx, vy := B.X-A.X, B.Y-A.Y, D.X-C.X, D.Y-C.Y
						n := ux*ux + uy*uy
						a, b := (ux*vx+uy*vy)/n, (ux*vy-uy*vx)/n
						if s := math.Hypot(a, b); s < .1 || s > 10 {
							continue
						}
						z := hyp{a, b, C.X - a*A.X + b*A.Y, C.Y - b*A.X - a*A.Y}
						hs = append(hs, z)
						vote[keyOf(z)]++
					}
				}
			}
		}
		sort.Slice(hs, func(i, j int) bool { return vote[keyOf(hs[i])] > vote[keyOf(hs[j])] })
		if len(hs) > 6000 {
			hs = hs[:6000]
		}
		test := sc
		if len(test) > 1500 {
			test = test[:1500]
		}
		for _, z := range hs {
			n, chk := 0, 0
			for _, s := range test {
				x, y := z.a*s.X-z.b*s.Y+z.tx, z.b*s.X+z.a*s.Y+z.ty
				if x < 0 || y < 0 || x >= float64(w) || y >= float64(h) {
					continue
				}
				chk++
				if gT.near(x, y, 3) >= 0 {
					n++
				}
				if chk == 80 && n < 7 {
					break
				}
			}
			if n > bestN {
				best, bestN, bestChk = z, n, chk
			}
		}
		// Zufallstreffer: Sterndichte * Suchflaeche
		pr := float64(len(img)) * math.Pi * 9 / float64(w*h)
		exp := pr * float64(bestChk)
		if bestN >= 8 && float64(bestN) > exp+6*math.Sqrt(exp+1) {
			break
		}
	}
	if bestN < 6 {
		return nil
	}
	m := &Model{S: 1, Os: 1, H: [9]float64{best.a, -best.b, best.tx, best.b, best.a, best.ty, 0, 0, 1}}
	return refine(cat, img, w, h, kind, m, false)
}

// refine passt das Modell ausgehend von m an alle gemeinsamen Sterne an
func refine(cat, img []Star, w, h int, kind string, m *Model, good bool) *Match {
	gi := newGrid(img, 16)
	collect := func(m *Model, r float64) (p []pair, fr []float64) {
		used := map[int]bool{}
		for _, s := range cat {
			x, y := m.at(s.X, s.Y)
			if x < -20 || y < -20 || x > float64(w)+20 || y > float64(h)+20 {
				continue
			}
			if j := gi.near(x, y, r); j >= 0 && !used[j] {
				used[j] = true
				p = append(p, pair{s.X, s.Y, img[j].X, img[j].Y})
				if img[j].Flux > 0 {
					fr = append(fr, s.Flux/img[j].Flux)
				}
			}
		}
		return
	}
	resid := func(m *Model, p []pair) float64 {
		var d []float64
		for _, q := range p {
			x, y := m.at(q.ax, q.ay)
			d = append(d, math.Hypot(x-q.bx, y-q.by))
		}
		return median64(d) * 1.2 // Median -> RMS (Rayleigh)
	}
	clip := func(m *Model, p []pair) []pair {
		lim := math.Max(3*resid(m, p), .3)
		var o []pair
		for _, q := range p {
			x, y := m.at(q.ax, q.ay)
			if math.Hypot(x-q.bx, y-q.by) < lim {
				o = append(o, q)
			}
		}
		return o
	}
	fitR := func(k string, r []float64, m0 *Model) (*Model, []pair, []float64) {
		m := m0
		var p []pair
		var fr []float64
		for _, rr := range r {
			p, fr = collect(m, rr)
			for i := 0; i < 3; i++ {
				kk := k
				if len(p) < 40 && (k == "p2" || k == "p3") {
					kk = "hom"
				}
				if len(p) < 30 && kk == "hom" { // wenige Sterne: starres Modell, sonst wird Messrauschen angepasst
					kk = "aff"
				}
				if len(p) < 20 && kk == "aff" && kind != "aff" {
					kk = "sim"
				}
				if len(p) < 6 {
					kk = "sim"
				}
				n := fitModel(p, kk)
				if n == nil {
					return nil, nil, nil
				}
				m = n
				p = clip(m, p)
			}
		}
		return m, p, fr
	}
	base := kind
	if kind == "auto" || kind == "p2" || kind == "p3" {
		base = "hom"
	}
	var p []pair
	var fr []float64
	if !good {
		m, p, fr = fitR("sim", []float64{4}, m)
		if m == nil || len(p) < 6 {
			return nil
		}
	} else if base == "sim" {
		m, p, fr = fitR("sim", []float64{3}, m)
	}
	if base != "sim" {
		m, p, fr = fitR(base, []float64{6, 3}, m)
		if m == nil {
			return nil
		}
	}
	if kind == "p2" || kind == "p3" || kind == "auto" {
		k := kind
		if k == "auto" {
			k = "p3"
		}
		if (len(p) >= 60 && kind != "auto" || len(p) >= 120) && covers(p, w, h) {
			m2, p2, f2 := fitR(k, []float64{8, 3, 2}, m)
			if m2 != nil && len(p2) >= len(p)*9/10 && (kind != "auto" || resid(m2, p2) < .8*resid(m, p)) {
				m, p, fr = m2, p2, f2
			}
		}
	}
	if len(p) < 6 {
		return nil
	}
	// Plausibilitaet gegen Zufall
	pr := float64(len(img)) * math.Pi * 9 / float64(w*h)
	in := 0
	for _, s := range cat {
		if x, y := m.at(s.X, s.Y); x >= 0 && y >= 0 && x < float64(w) && y < float64(h) {
			in++
		}
	}
	if ex := pr * float64(in); float64(len(p)) < ex+4*math.Sqrt(ex+1) {
		return nil
	}
	// Umkehrabbildung aus derselben Abbildung (dichtes Gitter statt nur Sterne)
	mt := &Match{Pairs: p, FluxR: median64(fr), RMS: resid(m, p), Inv: m}
	mt.Fwd = invert(m, p, w, h)
	if mt.Fwd == nil {
		return nil
	}
	x0, y0 := mt.Fwd.at(float64(w)/2, float64(h)/2)
	x1, y1 := mt.Fwd.at(float64(w)/2+100, float64(h)/2)
	mt.Rot = math.Atan2(y1-y0, x1-x0) * 180 / math.Pi
	mt.Sc = math.Hypot(x1-x0, y1-y0) / 100
	return mt
}

// covers prueft, ob die Paare genug Flaeche fuer Polynome abdecken
func covers(p []pair, w, h int) bool {
	var c [16]bool
	n := 0
	for _, q := range p {
		k := clampi(int(q.by/float64(h)*4), 0, 3)*4 + clampi(int(q.bx/float64(w)*4), 0, 3)
		if !c[k] {
			c[k] = true
			n++
		}
	}
	return n >= 14
}

func invert(m *Model, p []pair, w, h int) *Model {
	if m.Kind == 0 {
		// exakte Inverse der projektiven Matrix
		a := m.H
		adj := [9]float64{a[4]*a[8] - a[5]*a[7], a[2]*a[7] - a[1]*a[8], a[1]*a[5] - a[2]*a[4],
			a[5]*a[6] - a[3]*a[8], a[0]*a[8] - a[2]*a[6], a[2]*a[3] - a[0]*a[5],
			a[3]*a[7] - a[4]*a[6], a[1]*a[6] - a[0]*a[7], a[0]*a[4] - a[1]*a[3]}
		if adj[8] < 0 {
			for i := range adj {
				adj[i] = -adj[i]
			}
		}
		return &Model{Cx: m.Ox - 0, Cy: m.Oy, S: 1 / m.Os, Ox: m.Cx, Oy: m.Cy, Os: 1 / m.S, H: adj}
	}
	// Polynom: Gitter im Bild per Newton zurueckrechnen, dann anpassen
	g := fitModelRev(p)
	if g == nil {
		return nil
	}
	var q []pair
	for i := 0; i <= 12; i++ {
		for j := 0; j <= 12; j++ {
			tx, ty := float64(w-1)*float64(i)/12, float64(h-1)*float64(j)/12
			x, y := g.at(tx, ty)
			for it := 0; it < 12; it++ {
				a, b := m.at(x, y)
				ax, ay := m.at(x+1, y)
				bx, by := m.at(x, y+1)
				j11, j21, j12, j22 := ax-a, ay-b, bx-a, by-b
				d := j11*j22 - j12*j21
				if math.Abs(d) < 1e-9 {
					break
				}
				ex, ey := tx-a, ty-b
				x += (j22*ex - j12*ey) / d
				y += (j11*ey - j21*ex) / d
			}
			q = append(q, pair{tx, ty, x, y})
		}
	}
	k := "p3"
	if m.Kind == 1 {
		k = "aff"
	}
	return fitModel(q, k)
}
func fitModelRev(p []pair) *Model {
	q := make([]pair, len(p))
	for i, a := range p {
		q[i] = pair{a.bx, a.by, a.ax, a.ay}
	}
	return fitModel(q, "aff")
}
