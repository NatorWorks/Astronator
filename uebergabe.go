// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Uebergabe des fertigen Bilds an andere Programme

type programm struct {
	Name      string
	Befehl    []string // Aufruf; {} steht fuer die Bilddatei
	Format    string   // tiff16 tiff32 fits32 png16 jpg
	Gestreckt bool
	An        bool // fuer die naechste Uebergabe angehakt
}
type uebergabe struct {
	Programme []programm
	Auto      bool // nach dem Stapeln von selbst uebergeben
}

var formate = map[string]string{"fits32": ".fits", "fits16": ".fits", "tiff32": ".tif", "tiff16": ".tif", "png16": ".png", "png8": ".png", "jpg": ".jpg"}

func progDatei() string { return filepath.Join(cfgDir(), "programme.json") }
func ladeProgramme() (u uebergabe) {
	if b, err := os.ReadFile(progDatei()); err == nil {
		json.Unmarshal(b, &u)
	}
	u.pruefen()
	return
}
func (u *uebergabe) pruefen() {
	u.Programme = slices.DeleteFunc(u.Programme, func(p programm) bool { return len(p.Befehl) == 0 || p.Befehl[0] == "" })
	for i := range u.Programme {
		p := &u.Programme[i]
		if formate[p.Format] == "" {
			p.Format = "tiff16"
		}
		if !slices.Contains(p.Befehl, "{}") {
			p.Befehl = append(p.Befehl, "{}")
		}
		if p.Name == "" {
			p.Name = strings.TrimSuffix(filepath.Base(p.Befehl[0]), filepath.Ext(p.Befehl[0]))
		}
	}
	if len(u.Programme) > 40 {
		u.Programme = u.Programme[:40]
	}
}

// vorgabe: Astroprogramme bekommen FITS mit den linearen Werten, alle anderen ein gestrecktes TIFF
func vorgabe(name string, bef []string) programm {
	p := programm{Name: name, Befehl: bef, Format: "tiff16", Gestreckt: true}
	n := strings.ToLower(name + " " + strings.Join(bef, " "))
	for _, k := range []string{"siril", "pixinsight", "graxpert", "ds9", "kstars", "aladin", "starnet", "asi", "alignator", "fitswork"} {
		if strings.Contains(n, k) {
			p.Format, p.Gestreckt = "fits32", false
		}
	}
	return p
}

// gefunden listet installierte Programme, die Bilder oeffnen koennen
func gefunden() []programm {
	var o []programm
	have := map[string]bool{}
	for _, p := range sucheProgramme() {
		if k := strings.ToLower(p.Name); !have[k] && !strings.EqualFold(p.Name, appName) {
			have[k] = true
			o = append(o, p)
		}
	}
	sort.Slice(o, func(i, j int) bool { return strings.ToLower(o[i].Name) < strings.ToLower(o[j].Name) })
	return o
}

func speichere(p, format string, im *Image) error {
	switch format {
	case "fits32":
		return saveFITS(p, im, 32, nil)
	case "fits16":
		return saveFITS(p, im, 16, nil)
	case "tiff32":
		return saveTIFF(p, im, 32)
	case "tiff16":
		return saveTIFF(p, im, 16)
	case "png16":
		return savePNG(p, im, 16)
	case "png8":
		return savePNG(p, im, 8)
	case "jpg":
		return saveJPEG(p, im, 95)
	}
	return errors.New("Unbekanntes Format")
}
func gestreckt(im *Image, v Stretch) *Image {
	im = im.clone()
	sp := v.params(im)
	eachPx(im, func(p []float32) { sp.apply(p) })
	return im
}

// uebergeben schreibt je Format eine Datei und startet dann alle gewaehlten Programme
func (a *App) uebergeben(ctx context.Context, d *Doc, ps []programm, v Stretch) error {
	if d == nil {
		return errors.New("Kein Bild geöffnet.")
	}
	if len(ps) == 0 {
		return errors.New("Wähle mindestens ein Programm aus.")
	}
	dir := a.Set.OutDir
	if dir == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			h = os.TempDir()
		}
		dir = filepath.Join(h, "Astronator")
	}
	dir = filepath.Join(dir, "Uebergabe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("Ausgabeordner nicht beschreibbar: %w", err)
	}
	name := strings.TrimPrefix(safeSuffix(strings.TrimSuffix(d.Name, filepath.Ext(d.Name))), "_") + "_" + time.Now().Format("2006-01-02_15-04-05")
	fertig := map[string]string{}
	var ge *Image
	ok := 0
	for i, p := range ps {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		a.progress(float64(i)/float64(len(ps)), "Übergabe an %s", p.Name)
		str := p.Gestreckt && !strings.HasPrefix(p.Format, "fits")
		k := p.Format + fmt.Sprint(str)
		f := fertig[k]
		if f == "" {
			im := d.im
			f = filepath.Join(dir, name)
			if str && d.Linear {
				if ge == nil {
					ge = gestreckt(d.im, v)
				}
				im = ge
			} else if d.Linear {
				f += "_linear"
			}
			f += formate[p.Format]
			if err := speichere(f, p.Format, im); err != nil {
				return fmt.Errorf("Datei für die Übergabe nicht beschreibbar: %w", err)
			}
			fertig[k] = f
		}
		arg := slices.Clone(p.Befehl)
		for j := range arg {
			if arg[j] == "{}" {
				arg[j] = f
			}
		}
		if err := starteProgramm(arg); err != nil {
			a.logf("fehler", "%s ließ sich nicht starten: %v", p.Name, err)
			continue
		}
		ok++
		a.logf("ok", "An %s übergeben: %s", p.Name, f)
	}
	if ok == 0 {
		return errors.New("Keins der gewählten Programme ließ sich starten. Prüfe die Programmliste.")
	}
	return nil
}
