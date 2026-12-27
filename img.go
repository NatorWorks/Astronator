// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"math"
	"sort"
	"sync"
	"sync/atomic"
)

// Image: planares float32-Bild. NaN = keine Daten.
type Image struct {
	W, H int
	P    [][]float32
	CFA  *CFA
	Meta Meta
}

type Meta struct {
	Exp, ISO, Temp, Focal float64
	Filter, Camera        string
	TimeMS                int64
	Float                 bool // Quelle war 32-bit-Gleitkomma
	Kind, Type            string
	KISig                 [3]float64 // Rauschen vor dem ersten KI-Schritt, haelt die Netze im trainierten Bereich
}

// CFA: Farbfiltermuster, N=2 (Bayer) oder 6 (X-Trans); Werte 0=R 1=G 2=B
type CFA struct {
	N int
	M [36]uint8
}

func (c *CFA) at(x, y int) uint8 { return c.M[(y%c.N)*c.N+x%c.N] }
func (c *CFA) String() string {
	if c == nil {
		return ""
	}
	if c.N == 6 {
		return "X-Trans"
	}
	s := ""
	for i := 0; i < 4; i++ {
		s += string("RGB"[c.M[i]])
	}
	return s
}
func bayer(s string) *CFA {
	if len(s) != 4 {
		return nil
	}
	c := &CFA{N: 2}
	for i := 0; i < 4; i++ {
		switch s[i] {
		case 'R':
			c.M[i] = 0
		case 'G':
			c.M[i] = 1
		case 'B':
			c.M[i] = 2
		default:
			return nil
		}
	}
	return c
}
func (c *CFA) shift(dx, dy int) *CFA {
	n := &CFA{N: c.N}
	for y := 0; y < c.N; y++ {
		for x := 0; x < c.N; x++ {
			n.M[y*c.N+x] = c.at(x+dx, y+dy)
		}
	}
	return n
}

func newImage(w, h, c int) *Image {
	im := &Image{W: w, H: h}
	for i := 0; i < c; i++ {
		im.P = append(im.P, make([]float32, w*h))
	}
	return im
}
func (im *Image) clone() *Image {
	n := &Image{W: im.W, H: im.H, CFA: im.CFA, Meta: im.Meta}
	for _, p := range im.P {
		n.P = append(n.P, append([]float32(nil), p...))
	}
	return n
}

var nan32 = float32(math.NaN())

func isNaN(v float32) bool { return v != v }

// half2 halbiert ein Rohbild so, dass das Farbmuster erhalten bleibt (nur fuer die Vorschau)
func half2(im *Image) *Image {
	n := im.CFA.N
	if im.W < 2800 || im.H < 4*n {
		return im
	}
	o := newImage(im.W/(2*n)*n, im.H/(2*n)*n, 1)
	o.CFA, o.Meta = im.CFA, im.Meta
	p, q := im.P[0], o.P[0]
	pfor(o.H, func(a, b int) {
		for y := a; y < b; y++ {
			Y := (y/n*2)*n + y%n
			for x := 0; x < o.W; x++ {
				q[y*o.W+x] = p[Y*im.W+(x/n*2)*n+x%n]
			}
		}
	})
	return o
}

// pfor verteilt [0,n) in Bloecken auf alle Kerne. Panics der Helfer werden weitergereicht.
func pfor(n int, f func(a, b int)) {
	k := kerne()
	if n < 1 {
		return
	}
	block := n/(k*4) + 1
	var next int64
	var wg sync.WaitGroup
	var pmu sync.Mutex
	var perr any
	for i := 0; i < k; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					pmu.Lock()
					perr = r
					pmu.Unlock()
				}
			}()
			for {
				a := int(atomic.AddInt64(&next, int64(block))) - block
				if a >= n {
					return
				}
				f(a, min(a+block, n))
			}
		}()
	}
	wg.Wait()
	if perr != nil {
		panic(perr)
	}
}

func clampi(v, a, b int) int {
	if v < a {
		return a
	}
	if v > b {
		return b
	}
	return v
}
func clampf(v, a, b float64) float64 {
	if v < a {
		return a
	}
	if v > b {
		return b
	}
	return v
}

// quickselect; veraendert a
func kth(a []float32, k int) float32 {
	lo, hi := 0, len(a)-1
	for lo < hi {
		p := a[(lo+hi)/2]
		i, j := lo, hi
		for i <= j {
			for a[i] < p {
				i++
			}
			for a[j] > p {
				j--
			}
			if i <= j {
				a[i], a[j] = a[j], a[i]
				i++
				j--
			}
		}
		if k <= j {
			hi = j
		} else if k >= i {
			lo = i
		} else {
			break
		}
	}
	return a[k]
}
func median32(a []float32) float32 {
	n := len(a)
	if n == 0 {
		return 0
	}
	m := kth(a, n/2)
	if n%2 == 1 {
		return m
	}
	x := a[0]
	for _, v := range a[1 : n/2] {
		if v > x {
			x = v
		}
	}
	return (x + m) / 2
}
func median64(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	n := len(b)
	if n%2 == 1 {
		return b[n/2]
	}
	return (b[n/2-1] + b[n/2]) / 2
}

// medMad liefert Median und 1.4826*MAD einer Stichprobe
func medMad(p []float32, maxN int) (float64, float64) {
	step := len(p)/maxN + 1
	if step > 1 && step%2 == 0 {
		step++
	}
	s := make([]float32, 0, len(p)/step+1)
	for i := 0; i < len(p); i += step {
		if !isNaN(p[i]) {
			s = append(s, p[i])
		}
	}
	if len(s) == 0 {
		return 0, 0
	}
	m := median32(s)
	for i := range s {
		s[i] = float32(math.Abs(float64(s[i] - m)))
	}
	return float64(m), 1.4826 * float64(median32(s))
}

// gauss: separierbarer Gaussfilter (NaN wird als fehlend behandelt)
func gaussBlur(p []float32, w, h int, sigma float64) []float32 {
	r := int(math.Ceil(3 * sigma))
	k := make([]float32, r+1)
	for i := range k {
		k[i] = float32(math.Exp(-float64(i*i) / (2 * sigma * sigma)))
	}
	pass := func(src []float32, horiz bool) []float32 {
		dst := make([]float32, len(src))
		pfor(h, func(a, b int) {
			for y := a; y < b; y++ {
				for x := 0; x < w; x++ {
					var s, n float32
					for d := -r; d <= r; d++ {
						j := 0
						if horiz {
							xx := x + d
							if xx < 0 || xx >= w {
								continue
							}
							j = y*w + xx
						} else {
							yy := y + d
							if yy < 0 || yy >= h {
								continue
							}
							j = yy*w + x
						}
						v := src[j]
						if v != v {
							continue
						}
						ad := d
						if ad < 0 {
							ad = -ad
						}
						s += v * k[ad]
						n += k[ad]
					}
					if n > 0 {
						dst[y*w+x] = s / n
					} else {
						dst[y*w+x] = nan32
					}
				}
			}
		})
		return dst
	}
	return pass(pass(p, true), false)
}

// solve loest A x = b (Gauss mit Pivotsuche)
func solve(A [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	for i := 0; i < n; i++ {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(A[j][i]) > math.Abs(A[p][i]) {
				p = j
			}
		}
		if math.Abs(A[p][i]) < 1e-14 {
			return nil, false
		}
		A[i], A[p] = A[p], A[i]
		b[i], b[p] = b[p], b[i]
		for j := i + 1; j < n; j++ {
			f := A[j][i] / A[i][i]
			if f == 0 {
				continue
			}
			for k := i; k < n; k++ {
				A[j][k] -= f * A[i][k]
			}
			b[j] -= f * b[i]
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		s := b[i]
		for k := i + 1; k < n; k++ {
			s -= A[i][k] * x[k]
		}
		x[i] = s / A[i][i]
	}
	return x, true
}
func mat(n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
	}
	return m
}
