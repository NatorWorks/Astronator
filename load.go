// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

var rawExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("cr2 cr3 crw nef nrw arw srf sr2 dng raf orf rw2 pef ptx srw 3fr fff iiq mos mrw erf kdc dcr mef mdc raw rwl x3f gpr") {
		rawExt["."+e] = true
	}
}
func fileKind(p string) string {
	l := strings.ToLower(p)
	e := filepath.Ext(l)
	switch {
	case e == ".fit" || e == ".fits" || e == ".fts" || strings.HasSuffix(l, ".fits.gz") || strings.HasSuffix(l, ".fit.gz"):
		return "fits"
	case e == ".tif" || e == ".tiff":
		return "tiff"
	case e == ".png" || e == ".jpg" || e == ".jpeg":
		return "std"
	case rawExt[e]:
		return "raw"
	}
	return ""
}

func loadImage(path string, header bool) (im *Image, err error) {
	switch fileKind(path) {
	case "fits":
		im, err = loadFITS(path, header)
	case "tiff":
		im, err = loadTIFF(path, header)
	case "raw":
		im, err = loadRaw(path, header)
	case "std":
		im, err = loadStd(path, header)
	default:
		return nil, errors.New("Dateiformat wird nicht unterstützt")
	}
	if err == nil && im.Meta.TimeMS == 0 {
		if st, e := os.Stat(path); e == nil {
			im.Meta.TimeMS = st.ModTime().UnixMilli()
		}
	}
	return
}

func loadStd(path string, header bool) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	meta := Meta{Temp: math.NaN(), Kind: strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))}
	if header {
		c, _, err := image.DecodeConfig(bufio.NewReader(f))
		if err != nil {
			return nil, err
		}
		n := 3
		if c.ColorModel == color.GrayModel || c.ColorModel == color.Gray16Model {
			n = 1
		}
		return &Image{W: c.Width, H: c.Height, P: make([][]float32, n), Meta: meta}, nil
	}
	s, _, err := image.Decode(bufio.NewReader(f))
	if err != nil {
		return nil, err
	}
	b := s.Bounds()
	n := 3
	if m := s.ColorModel(); m == color.GrayModel || m == color.Gray16Model {
		n = 1
	}
	im := newImage(b.Dx(), b.Dy(), n)
	im.Meta = meta
	pfor(im.H, func(a, e int) {
		for y := a; y < e; y++ {
			for x := 0; x < im.W; x++ {
				r, g, bl, _ := s.At(b.Min.X+x, b.Min.Y+y).RGBA()
				i := y*im.W + x
				im.P[0][i] = float32(r) / 65535
				if n == 3 {
					im.P[1][i] = float32(g) / 65535
					im.P[2][i] = float32(bl) / 65535
				}
			}
		}
	})
	return im, nil
}

func savePNG(path string, im *Image, bits int) error {
	return writeAtomic(path, func(w *bufio.Writer) error {
		var m image.Image
		r := image.Rect(0, 0, im.W, im.H)
		get := func(c, i int) float64 { return clampf(float64(im.P[min(c, len(im.P)-1)][i]), 0, 1) }
		if bits == 16 {
			o := image.NewNRGBA64(r)
			for i := 0; i < im.W*im.H; i++ {
				for c := 0; c < 3; c++ {
					binary.BigEndian.PutUint16(o.Pix[i*8+c*2:], uint16(get(c, i)*65535+.5))
				}
				o.Pix[i*8+6], o.Pix[i*8+7] = 255, 255
			}
			m = o
		} else {
			m = toRGBA(im)
		}
		return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, m)
	})
}
func toRGBA(im *Image) *image.RGBA {
	o := image.NewRGBA(image.Rect(0, 0, im.W, im.H))
	pfor(im.H, func(a, b int) {
		for i := a * im.W; i < b*im.W; i++ {
			for c := 0; c < 3; c++ {
				v := im.P[min(c, len(im.P)-1)][i]
				if !(v > 0) {
					v = 0
				} else if v > 1 {
					v = 1
				}
				o.Pix[i*4+c] = uint8(v*255 + .5)
			}
			o.Pix[i*4+3] = 255
		}
	})
	return o
}
func saveJPEG(path string, im *Image, q int) error {
	if im.W > 65535 || im.H > 65535 {
		return errors.New("Bild ist zu groß für JPEG")
	}
	return writeAtomic(path, func(w *bufio.Writer) error { return jpeg.Encode(w, toRGBA(im), &jpeg.Options{Quality: q}) })
}

// Store: Zwischenbild auf der Platte; u16 mit Skalierung (0 = keine Daten) oder f32
type Store struct {
	Path    string
	W, H, C int
	F32     bool
	Lo, Hi  float32
	CFA     *CFA
}

func writeStore(path string, im *Image, f32 bool) (*Store, error) {
	s := &Store{Path: path, W: im.W, H: im.H, C: len(im.P), F32: f32, CFA: im.CFA, Lo: 1e9, Hi: -1e9}
	if !f32 {
		for _, p := range im.P {
			for _, v := range p {
				if v < s.Lo {
					s.Lo = v
				}
				if v > s.Hi {
					s.Hi = v
				}
			}
		}
		s.Lo = max(s.Lo, -0.05)
		s.Hi = min(s.Hi, 1.5)
		if s.Hi <= s.Lo {
			s.Hi = s.Lo + 1e-3
		}
	}
	err := writeAtomic(path, func(w *bufio.Writer) error {
		if f32 {
			for _, p := range im.P {
				if _, e := w.Write(unsafe.Slice((*byte)(unsafe.Pointer(&p[0])), len(p)*4)); e != nil {
					return e
				}
			}
			return nil
		}
		k := 65534 / (s.Hi - s.Lo)
		buf := make([]uint16, im.W)
		for _, p := range im.P {
			for y := 0; y < im.H; y++ {
				for x, v := range p[y*im.W : (y+1)*im.W] {
					if v != v {
						buf[x] = 0
					} else {
						t := (v-s.Lo)*k + 1.5
						if t < 1 {
							t = 1
						} else if t > 65535 {
							t = 65535
						}
						buf[x] = uint16(t)
					}
				}
				if _, e := w.Write(unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), len(buf)*2)); e != nil {
					return e
				}
			}
		}
		return nil
	})
	return s, err
}
func (s *Store) bpp() int {
	if s.F32 {
		return 4
	}
	return 2
}

// readRows liest Zeilen [y,y+n) des Kanals c nach dst
func (s *Store) readRows(f *os.File, c, y, n int, dst []float32) error {
	N := n * s.W
	off := (int64(c)*int64(s.H) + int64(y)) * int64(s.W) * int64(s.bpp())
	if s.F32 {
		_, e := f.ReadAt(unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), N*4), off)
		return e
	}
	buf := make([]uint16, N)
	if _, e := f.ReadAt(unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), N*2), off); e != nil {
		return e
	}
	k := (s.Hi - s.Lo) / 65534
	for i, u := range buf {
		if u == 0 {
			dst[i] = nan32
		} else {
			dst[i] = s.Lo + float32(u-1)*k
		}
	}
	return nil
}
func (s *Store) load() (*Image, error) {
	f, err := os.Open(s.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	im := newImage(s.W, s.H, s.C)
	im.CFA = s.CFA
	for c := range im.P {
		if err := s.readRows(f, c, 0, s.H, im.P[c]); err != nil {
			return nil, err
		}
	}
	return im, nil
}
