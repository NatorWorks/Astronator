// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

func loadTIFF(path string, header bool) (im *Image, err error) {
	defer func() {
		if r := recover(); r != nil {
			im, err = nil, errors.New("TIFF-Datei ist beschädigt")
		}
	}()
	d, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(d) < 8 {
		return nil, errors.New("keine TIFF-Datei")
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if string(d[:2]) == "MM" {
		bo = binary.BigEndian
	} else if string(d[:2]) != "II" {
		return nil, errors.New("keine TIFF-Datei")
	}
	if bo.Uint16(d[2:]) != 42 {
		return nil, errors.New("BigTIFF wird nicht unterstützt")
	}
	tags := map[uint16][]uint32{}
	o := int(bo.Uint32(d[4:]))
	n := int(bo.Uint16(d[o:]))
	for i := 0; i < n; i++ {
		e := d[o+2+i*12:]
		t, ty, cnt := bo.Uint16(e), bo.Uint16(e[2:]), int(bo.Uint32(e[4:]))
		sz := map[uint16]int{1: 1, 3: 2, 4: 4}[ty]
		if sz == 0 || cnt > len(d) {
			continue
		}
		v := e[8:]
		if sz*cnt > 4 {
			v = d[bo.Uint32(e[8:]):]
		}
		a := make([]uint32, cnt)
		for j := range a {
			switch sz {
			case 1:
				a[j] = uint32(v[j])
			case 2:
				a[j] = uint32(bo.Uint16(v[j*2:]))
			case 4:
				a[j] = bo.Uint32(v[j*4:])
			}
		}
		tags[t] = a
	}
	g := func(t uint16, def int) int {
		if v := tags[t]; len(v) > 0 {
			return int(v[0])
		}
		return def
	}
	w, h, bps, spp := g(256, 0), g(257, 0), g(258, 1), g(277, 1)
	comp, pred, planar, sf, photo := g(259, 1), g(317, 1), g(284, 1), g(339, 1), g(262, 1)
	if w < 1 || h < 1 || w > 200000 || h > 200000 {
		return nil, errors.New("ungültige TIFF-Bildgröße")
	}
	if bps != 8 && bps != 16 && bps != 32 {
		return nil, fmt.Errorf("TIFF mit %d Bit wird nicht unterstützt", bps)
	}
	if photo == 3 || photo == 6 {
		return nil, errors.New("TIFF-Farbmodell wird nicht unterstützt")
	}
	c := 1
	if spp >= 3 {
		c = 3
	}
	im = &Image{W: w, H: h, Meta: Meta{Temp: math.NaN(), Kind: "TIFF", Float: bps == 32}}
	if header {
		im.P = make([][]float32, c)
		return im, nil
	}
	im = newImage(w, h, c)
	im.Meta = Meta{Temp: math.NaN(), Kind: "TIFF", Float: bps == 32}
	off, cnt := tags[273], tags[279]
	bw, bh := w, g(278, h)
	if bh > h {
		bh = h
	}
	tiled := len(tags[324]) > 0
	if tiled {
		off, cnt, bw, bh = tags[324], tags[325], g(322, w), g(323, h)
	}
	perBlk := spp
	planes := 1
	if planar == 2 {
		perBlk, planes = 1, spp
	}
	across := (w + bw - 1) / bw
	down := (h + bh - 1) / bh
	B := bps / 8
	for pl := 0; pl < planes; pl++ {
		for by := 0; by < down; by++ {
			for bx := 0; bx < across; bx++ {
				k := pl*across*down + by*across + bx
				rows := bh
				if !tiled {
					rows = min(bh, h-by*bh)
				}
				want := bw * rows * perBlk * B
				var src []byte
				if len(cnt) > k {
					src = d[off[k] : off[k]+cnt[k]]
				} else {
					src = d[off[k]:]
				}
				var raw []byte
				switch comp {
				case 1:
					raw = append([]byte(nil), src...)
				case 5:
					raw = lzwTIFF(src, want)
				case 8, 32946:
					zr, e := zlib.NewReader(bytes.NewReader(src))
					if e != nil {
						return nil, e
					}
					raw, _ = io.ReadAll(io.LimitReader(zr, int64(want)))
				case 32773:
					raw = packbits(src, want)
				default:
					return nil, fmt.Errorf("TIFF-Kompression %d wird nicht unterstützt", comp)
				}
				if len(raw) < want {
					raw = append(raw, make([]byte, want-len(raw))...)
				}
				rb := bw * perBlk * B
				for y := 0; y < rows && by*bh+y < h; y++ {
					row := raw[y*rb : y*rb+rb]
					var bo2 = bo
					if pred == 2 {
						for x := perBlk; x < bw*perBlk; x++ {
							switch B {
							case 1:
								row[x] += row[x-perBlk]
							case 2:
								bo.PutUint16(row[x*2:], bo.Uint16(row[x*2:])+bo.Uint16(row[(x-perBlk)*2:]))
							case 4:
								bo.PutUint32(row[x*4:], bo.Uint32(row[x*4:])+bo.Uint32(row[(x-perBlk)*4:]))
							}
						}
					} else if pred == 3 {
						for x := perBlk; x < rb; x++ {
							row[x] += row[x-perBlk]
						}
						t := make([]byte, rb)
						m := bw * perBlk
						for x := 0; x < m; x++ {
							for b := 0; b < B; b++ {
								t[x*B+b] = row[b*m+x]
							}
						}
						row = t
						bo2 = binary.BigEndian
					}
					for s := 0; s < perBlk; s++ {
						ch := s
						if planes > 1 {
							ch = pl
						}
						if ch >= c {
							continue
						}
						for x := 0; x < bw && bx*bw+x < w; x++ {
							q := row[(x*perBlk+s)*B:]
							var v float32
							switch B {
							case 1:
								v = float32(q[0]) / 255
							case 2:
								v = float32(bo2.Uint16(q)) / 65535
							case 4:
								if sf == 3 {
									v = math.Float32frombits(bo2.Uint32(q))
								} else {
									v = float32(float64(bo2.Uint32(q)) / 4294967295)
								}
							}
							if photo == 0 {
								v = 1 - v
							}
							im.P[ch][(by*bh+y)*w+bx*bw+x] = v
						}
					}
				}
			}
		}
	}
	return im, nil
}

func packbits(s []byte, want int) []byte {
	o := make([]byte, 0, want)
	for i := 0; i < len(s) && len(o) < want; {
		n := int(int8(s[i]))
		i++
		if n >= 0 {
			o = append(o, s[i:min(i+n+1, len(s))]...)
			i += n + 1
		} else if n != -128 {
			for k := 0; k < 1-n; k++ {
				o = append(o, s[i])
			}
			i++
		}
	}
	return o
}

func lzwTIFF(s []byte, want int) []byte {
	out := make([]byte, 0, want+4096)
	type ent struct{ off, n int }
	var tab [4097]ent
	next, bits := 258, 9
	var acc uint32
	nb, prev := 0, ent{-1, 0}
	for i := 0; ; {
		for nb < bits {
			if i >= len(s) {
				return out
			}
			acc = acc<<8 | uint32(s[i])
			i++
			nb += 8
		}
		code := int(acc>>(nb-bits)) & (1<<bits - 1)
		nb -= bits
		if code == 257 || len(out) >= want {
			return out
		}
		if code == 256 {
			next, bits, prev = 258, 9, ent{-1, 0}
			continue
		}
		st := len(out)
		if code < 256 {
			out = append(out, byte(code))
		} else if code < next {
			e := tab[code]
			out = append(out, out[e.off:e.off+e.n]...)
		} else {
			if prev.off < 0 {
				return out
			}
			out = append(out, out[prev.off:prev.off+prev.n]...)
			out = append(out, out[prev.off])
		}
		if prev.off >= 0 && next < 4096 {
			tab[next] = ent{prev.off, prev.n + 1}
			next++
		}
		prev = ent{st, len(out) - st}
		if next >= 511 && bits == 9 {
			bits = 10
		}
		if next >= 1023 && bits == 10 {
			bits = 11
		}
		if next >= 2047 && bits == 11 {
			bits = 12
		}
	}
}

func saveTIFF(path string, im *Image, bits int) error {
	c := len(im.P)
	B := bits / 8
	data := im.W * im.H * c * B
	if int64(im.W)*int64(im.H)*int64(c)*int64(B) > 4200000000 {
		return errors.New("Bild ist zu groß für TIFF, bitte als FITS speichern")
	}
	le := binary.LittleEndian
	type tg struct {
		t, ty uint16
		n, v  uint32
	}
	// Aufbau: Kopf(8) IFD Zusatzdaten Pixel
	nt := 12
	ex := 8 + 2 + nt*12 + 4
	px := ex + 32
	bp, sf := uint32(bits), uint32(1)
	if bits == 32 {
		sf = 3
	}
	ph := uint32(1)
	if c == 3 {
		ph = 2
	}
	bv, sv := bp, sf
	if c == 3 {
		bv, sv = uint32(ex), uint32(ex+8)
	}
	t := []tg{{256, 4, 1, uint32(im.W)}, {257, 4, 1, uint32(im.H)}, {258, 3, uint32(c), bv}, {259, 3, 1, 1}, {262, 3, 1, ph},
		{273, 4, 1, uint32(px)}, {277, 3, 1, uint32(c)}, {278, 4, 1, uint32(im.H)}, {279, 4, 1, uint32(data)}, {284, 3, 1, 1}, {296, 3, 1, 1}, {339, 3, uint32(c), sv}}
	return writeAtomic(path, func(w *bufio.Writer) error {
		w.WriteString("II*\x00\x08\x00\x00\x00")
		b := make([]byte, px-8)
		le.PutUint16(b, uint16(nt))
		for i, e := range t {
			q := b[2+i*12:]
			le.PutUint16(q, e.t)
			le.PutUint16(q[2:], e.ty)
			le.PutUint32(q[4:], e.n)
			le.PutUint32(q[8:], e.v)
		}
		for i := 0; i < 3; i++ {
			le.PutUint16(b[ex-8+i*2:], uint16(bp))
			le.PutUint16(b[ex+i*2:], uint16(sf))
		}
		w.Write(b)
		row := make([]byte, im.W*c*B)
		for y := 0; y < im.H; y++ {
			for ch := 0; ch < c; ch++ {
				for x := 0; x < im.W; x++ {
					v := im.P[ch][y*im.W+x]
					if isNaN(v) {
						v = 0
					}
					q := row[(x*c+ch)*B:]
					switch bits {
					case 8:
						q[0] = uint8(clampf(float64(v), 0, 1)*255 + .5)
					case 16:
						le.PutUint16(q, uint16(clampf(float64(v), 0, 1)*65535+.5))
					default:
						le.PutUint32(q, math.Float32bits(v))
					}
				}
			}
			if _, e := w.Write(row); e != nil {
				return e
			}
		}
		return nil
	})
}
