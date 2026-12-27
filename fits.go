// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

func fitsHeader(r io.Reader) (map[string]string, error) {
	h := map[string]string{}
	blk := make([]byte, 2880)
	for n := 0; n < 2000; n++ {
		if _, err := io.ReadFull(r, blk); err != nil {
			return nil, errors.New("FITS-Header unvollständig")
		}
		if n == 0 && string(blk[:6]) != "SIMPLE" && string(blk[:8]) != "XTENSION" {
			return nil, errors.New("keine FITS-Datei")
		}
		for i := 0; i < 36; i++ {
			c := string(blk[i*80 : i*80+80])
			k := strings.TrimSpace(c[:8])
			if k == "END" {
				return h, nil
			}
			if c[8:10] != "= " {
				continue
			}
			v := strings.TrimSpace(c[10:])
			if strings.HasPrefix(v, "'") {
				if e := strings.Index(v[1:], "'"); e >= 0 {
					v = strings.TrimSpace(v[1 : 1+e])
				}
			} else if e := strings.Index(v, "/"); e >= 0 {
				v = strings.TrimSpace(v[:e])
			}
			if _, ok := h[k]; !ok {
				h[k] = v
			}
		}
	}
	return nil, errors.New("FITS-Header zu lang")
}

func loadFITS(path string, header bool) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var size int64 = 1 << 62
	if st, e := f.Stat(); e == nil {
		size = st.Size()
	}
	var r io.Reader = bufio.NewReaderSize(f, 1<<20)
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		size *= 1100
		if r, err = gzip.NewReader(r); err != nil {
			return nil, err
		}
	}
	h, err := fitsHeader(r)
	if err != nil {
		return nil, err
	}
	num := func(keys ...string) float64 {
		for _, k := range keys {
			if v, ok := h[k]; ok {
				if x, e := strconv.ParseFloat(strings.Replace(v, "D", "E", 1), 64); e == nil {
					return x
				}
			}
		}
		return math.NaN()
	}
	iv := func(k string, d int) int {
		if x := num(k); x == x {
			return int(x)
		}
		return d
	}
	if iv("NAXIS", 0) == 0 {
		// Bild liegt in der ersten Erweiterung
		if h, err = fitsHeader(r); err != nil {
			return nil, errors.New("FITS enthält kein Bild")
		}
		if h["XTENSION"] != "IMAGE" {
			return nil, errors.New("komprimiertes FITS (.fz) bzw. Tabelle wird nicht unterstützt, bitte vorher entpacken")
		}
	}
	w, ht, c := iv("NAXIS1", 0), iv("NAXIS2", 0), 1
	if iv("NAXIS", 0) >= 3 {
		c = iv("NAXIS3", 1)
	}
	bp := iv("BITPIX", 0)
	if w < 1 || ht < 1 || w > 200000 || ht > 200000 || c < 1 {
		return nil, errors.New("ungültige FITS-Bildgröße")
	}
	im := &Image{W: w, H: ht}
	z := func(x float64) float64 {
		if x != x {
			return 0
		}
		return x
	}
	im.Meta = Meta{Exp: z(num("EXPTIME", "EXPOSURE")), ISO: z(num("ISOSPEED", "GAIN")), Temp: num("CCD-TEMP", "DET-TEMP"),
		Filter: h["FILTER"], Camera: h["INSTRUME"], Focal: z(num("FOCALLEN")), Float: bp < 0 || bp == 32, Kind: "FITS", Type: h["IMAGETYP"]}
	if d := h["DATE-OBS"]; d != "" {
		for _, l := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05Z", "2006-01-02T15:04", "2006-01-02"} {
			if t, e := time.Parse(l, d); e == nil {
				im.Meta.TimeMS = t.UnixMilli()
				break
			}
		}
	}
	if b := h["BAYERPAT"]; b != "" && c == 1 {
		if cf := bayer(strings.ToUpper(b)); cf != nil {
			im.CFA = cf.shift(((iv("XBAYROFF", 0)%2)+2)%2, ((iv("YBAYROFF", 0)%2)+2)%2)
		}
	}
	if c == 2 {
		c = 1
	} else if c > 3 {
		c = 3
	}
	if header {
		im.P = make([][]float32, c)
		return im, nil
	}
	bsz := bp / 8
	if bsz < 0 {
		bsz = -bsz
	}
	if bsz == 0 || int64(w)*int64(ht)*int64(c)*int64(bsz) > size {
		return nil, errors.New("FITS-Datei ist unvollständig")
	}
	scale, zero := num("BSCALE"), z(num("BZERO"))
	if scale != scale {
		scale = 1
	}
	norm := 1.0
	switch bp {
	case 8:
		norm = 1.0 / 255
	case 16:
		norm = 1.0 / 65535
		if zero == 0 && scale == 1 {
			norm = 1.0 / 32767
		}
	case 32:
		norm = 1.0 / 4294967295
	}
	buf := make([]byte, w*bsz)
	var maxv float32
	for i := 0; i < c; i++ {
		p := make([]float32, w*ht)
		for y := 0; y < ht; y++ {
			if _, err := io.ReadFull(r, buf); err != nil {
				return nil, errors.New("FITS-Datei ist unvollständig")
			}
			row := p[y*w : y*w+w]
			for x := range row {
				var v float64
				switch bp {
				case 8:
					v = float64(buf[x])
				case 16:
					v = float64(int16(binary.BigEndian.Uint16(buf[x*2:])))
				case 32:
					v = float64(int32(binary.BigEndian.Uint32(buf[x*4:])))
				case -32:
					v = float64(math.Float32frombits(binary.BigEndian.Uint32(buf[x*4:])))
				case -64:
					v = math.Float64frombits(binary.BigEndian.Uint64(buf[x*8:]))
				default:
					return nil, fmt.Errorf("BITPIX %d wird nicht unterstützt", bp)
				}
				row[x] = float32((v*scale + zero) * norm)
				if row[x] > maxv {
					maxv = row[x]
				}
			}
		}
		im.P = append(im.P, p)
	}
	// Gleitkomma-FITS in ADU statt 0..1
	if bp < 0 && maxv > 16 {
		for _, p := range im.P {
			for i := range p {
				p[i] /= 65535
			}
		}
	}
	if strings.HasPrefix(strings.ToUpper(h["ROWORDER"]), "BOTTOM") {
		for _, p := range im.P {
			for y := 0; y < ht/2; y++ {
				a, b := p[y*w:y*w+w], p[(ht-1-y)*w:(ht-y)*w]
				for x := range a {
					a[x], b[x] = b[x], a[x]
				}
			}
		}
	}
	return im, nil
}

func saveFITS(path string, im *Image, bits int, extra map[string]string) error {
	var hd bytes.Buffer
	card := func(k, v string) { fmt.Fprintf(&hd, "%-80.80s", fmt.Sprintf("%-8s= %20s", k, v)) }
	str := func(k, v string) {
		v = strings.Map(func(r rune) rune {
			if r < 32 || r > 126 || r == '\'' {
				return '_'
			}
			return r
		}, v)
		fmt.Fprintf(&hd, "%-80.80s", fmt.Sprintf("%-8s= '%-8s'", k, v))
	}
	card("SIMPLE", "T")
	if bits == 16 {
		card("BITPIX", "16")
	} else {
		card("BITPIX", "-32")
	}
	na := 2
	if len(im.P) > 1 {
		na = 3
	}
	card("NAXIS", strconv.Itoa(na))
	card("NAXIS1", strconv.Itoa(im.W))
	card("NAXIS2", strconv.Itoa(im.H))
	if na == 3 {
		card("NAXIS3", strconv.Itoa(len(im.P)))
	}
	if bits == 16 {
		card("BZERO", "32768")
		card("BSCALE", "1")
	}
	str("ROWORDER", "TOP-DOWN")
	str("PROGRAM", appName)
	if im.Meta.Exp > 0 {
		card("EXPTIME", strconv.FormatFloat(im.Meta.Exp, 'f', 3, 64))
	}
	if im.Meta.Filter != "" {
		str("FILTER", im.Meta.Filter)
	}
	if im.CFA != nil && im.CFA.N == 2 {
		str("BAYERPAT", im.CFA.String())
	}
	for k, v := range extra {
		str(k, v)
	}
	fmt.Fprintf(&hd, "%-80s", "END")
	for hd.Len()%2880 != 0 {
		hd.WriteByte(' ')
	}
	return writeAtomic(path, func(w *bufio.Writer) error {
		w.Write(hd.Bytes())
		n := 0
		for _, p := range im.P {
			for _, v := range p {
				if isNaN(v) {
					v = 0
				}
				if bits == 16 {
					var b [2]byte
					binary.BigEndian.PutUint16(b[:], uint16(int(clampf(float64(v), 0, 1)*65535+.5)-32768))
					w.Write(b[:])
					n += 2
				} else {
					var b [4]byte
					binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
					w.Write(b[:])
					n += 4
				}
			}
		}
		for ; n%2880 != 0; n++ {
			w.WriteByte(0)
		}
		return nil
	})
}

// writeAtomic schreibt erst in eine Nebendatei, damit nie eine halbe Datei zurueckbleibt
func writeAtomic(path string, f func(*bufio.Writer) error) error {
	tmp := path + ".teil"
	o, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(o, 1<<20)
	err = f(w)
	if e := w.Flush(); err == nil {
		err = e
	}
	if e := o.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
