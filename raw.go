// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

/*
#cgo CFLAGS: -I${SRCDIR}/raw
#cgo linux LDFLAGS: -L${SRCDIR}/raw/lib/linux -lfappraw -lm
#cgo windows LDFLAGS: -L${SRCDIR}/raw/lib/windows -lfappraw -lws2_32 -lm
#include <stdlib.h>
#include "shim.h"
*/
import "C"
import (
	"fmt"
	"math"
	"strings"
	"unsafe"
)

func loadRaw(path string, header bool) (*Image, error) {
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	var o C.fapp_raw
	ho := C.int(0)
	if header {
		ho = 1
	}
	if e := C.fapp_raw_open(cs, &o, ho); e != 0 {
		return nil, fmt.Errorf("RAW nicht lesbar: %s", C.GoString(&o.err[0]))
	}
	defer C.fapp_raw_free(&o)
	im := &Image{W: int(o.w), H: int(o.h)}
	im.Meta = Meta{Exp: float64(o.shutter), ISO: float64(o.iso), Temp: math.NaN(), Focal: float64(o.focal),
		Camera: strings.TrimSpace(C.GoString(&o.camera[0])), TimeMS: int64(o.ts) * 1000, Kind: "RAW"}
	if o.filters == 9 {
		c := &CFA{N: 6}
		for i := 0; i < 36; i++ {
			c.M[i] = uint8(o.cfa6[i])
		}
		im.CFA = c
	} else if o.filters != 0 {
		c := &CFA{N: 2}
		for i := 0; i < 4; i++ {
			c.M[i] = uint8(o.cfa[i])
		}
		im.CFA = c
	}
	if header {
		return im, nil
	}
	n := im.W * im.H
	src := unsafe.Slice((*float32)(unsafe.Pointer(o.data)), n*int(o.planes))
	scale := float32(1 / math.Max(1, float64(o.white-o.black)))
	for c := 0; c < int(o.planes); c++ {
		p := make([]float32, n)
		for i, v := range src[c*n : (c+1)*n] {
			p[i] = v * scale
		}
		im.P = append(im.P, p)
	}
	return im, nil
}
