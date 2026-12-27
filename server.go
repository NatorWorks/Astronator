// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const appName = "Astronator"
const appVersion = "1.0.1"

//go:embed LICENSE LIZENZEN.txt
var lizenzFS embed.FS

//go:embed ui
var uiFS embed.FS

func cfgDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Astronator")
	os.MkdirAll(d, 0o755)
	return d
}

func (a *App) newTmp() error {
	base := os.Getenv("ASTRONATOR_TMP")
	if base == "" {
		c, err := os.UserCacheDir()
		if err != nil {
			c = os.TempDir()
		}
		base = filepath.Join(c, "Astronator")
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	// Reste abgestuerzter Sitzungen entfernen
	old, _ := filepath.Glob(filepath.Join(base, "sitzung-*"))
	for _, o := range old {
		if st, e := os.Stat(o); e == nil && time.Since(st.ModTime()) > 72*time.Hour {
			os.RemoveAll(o)
		}
	}
	d, err := os.MkdirTemp(base, "sitzung-")
	a.tmp = d
	return err
}

type httpErr struct {
	code int
	msg  string
}

func (e httpErr) Error() string { return e.msg }

func (a *App) start(name string, f func(ctx context.Context) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.job != "" {
		return errors.New("Es läuft bereits eine Berechnung.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.job, a.cancel, a.prog, a.progTxt, a.jobErr = name, cancel, -1, name, ""
	a.notify()
	debug.SetMemoryLimit(int64(a.Set.MemGB * 1.2e9))
	go func() {
		t := time.Now()
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("interner Fehler: %v", r)
					os.WriteFile(filepath.Join(cfgDir(), "fehler.txt"), debug.Stack(), 0o644)
				}
			}()
			err = f(ctx)
		}()
		cancel()
		if errors.Is(err, context.Canceled) {
			a.logf("warn", "%s abgebrochen", name)
			err = nil
		} else if err != nil {
			a.logf("fehler", "%v", err)
		} else if d := time.Since(t); d > 3*time.Second {
			a.logf("info", "%s: %s", name, dur(d.Seconds()))
		}
		a.mu.Lock()
		a.job, a.prog, a.progTxt = "", 0, ""
		a.jobN++
		a.lastJob = name
		if err != nil {
			a.jobErr = err.Error()
		}
		a.notify()
		a.mu.Unlock()
		debug.FreeOSMemory()
	}()
	return nil
}

func guessType(p, hdr string) string {
	for _, s := range []string{hdr, filepath.Base(p), filepath.Base(filepath.Dir(p))} {
		s = strings.ToLower(s)
		switch {
		case strings.Contains(s, "darkflat") || strings.Contains(s, "dark flat") || strings.Contains(s, "dark-flat") || strings.Contains(s, "flatdark") || strings.Contains(s, "flat dark"):
			return "darkflat"
		case strings.Contains(s, "light"):
			return "light"
		case strings.Contains(s, "dark"):
			return "dark"
		case strings.Contains(s, "flat"):
			return "flat"
		case strings.Contains(s, "bias") || strings.Contains(s, "offset"):
			return "bias"
		}
	}
	return "light"
}

func (a *App) add(ctx context.Context, paths []string, typ string, sess int) error {
	a.mu.Lock()
	outDir := a.Set.OutDir
	a.mu.Unlock()
	var files []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			// eigene Ergebnisse und Master nicht wieder als Aufnahmen einlesen
			if d.IsDir() && q != p && (strings.HasPrefix(d.Name(), ".") || d.Name() == "Astronator" || q == outDir) {
				return filepath.SkipDir
			}
			if !d.IsDir() && fileKind(q) != "" && !strings.HasPrefix(d.Name(), "Stapel_") {
				files = append(files, q)
			}
			return ctx.Err()
		})
	}
	a.mu.Lock()
	have := map[string]bool{}
	for _, f := range a.Frames {
		have[f.Path] = true
	}
	a.mu.Unlock()
	files = slices.DeleteFunc(files, func(p string) bool { return have[p] || fileKind(p) == "" })
	if len(files) == 0 {
		return errors.New("Keine neuen lesbaren Bilder gefunden.")
	}
	out := make([]*Frame, len(files))
	var n int64
	err := each(ctx, len(files), 4, func(i int) error {
		im, err := loadImage(files[i], true)
		if err != nil {
			a.logf("fehler", "%s: %v", filepath.Base(files[i]), err)
			return nil
		}
		m := im.Meta
		if m.Temp != m.Temp {
			m.Temp = -999
		}
		t := typ
		if t == "auto" {
			t = guessType(files[i], m.Type)
		}
		c := len(im.P)
		if c == 0 {
			c = 1
		}
		out[i] = &Frame{Path: files[i], Type: t, Session: sess, On: true, W: im.W, H: im.H, C: c, Exp: m.Exp, ISO: m.ISO, Temp: m.Temp,
			Filter: m.Filter, Camera: m.Camera, Bayer: im.CFA.String(), Kind: m.Kind, TimeMS: m.TimeMS,
			Master: strings.Contains(strings.ToLower(m.Type+" "+filepath.Base(files[i])), "master")}
		a.progress(float64(atomic.AddInt64(&n, 1))/float64(len(files)), "Dateien einlesen")
		return nil
	})
	if err != nil {
		return err
	}
	a.mu.Lock()
	k := 0
	for _, f := range out {
		if f != nil {
			a.nextID++
			f.ID = a.nextID
			a.Frames = append(a.Frames, f)
			k++
		}
	}
	if a.Set.OutDir == "" && k > 0 {
		for _, f := range out {
			if f != nil {
				d := filepath.Dir(f.Path)
				if b := strings.ToLower(filepath.Base(d)); strings.HasPrefix(b, "light") || strings.HasPrefix(b, "dark") || strings.HasPrefix(b, "flat") || strings.HasPrefix(b, "bias") {
					d = filepath.Dir(d)
				}
				a.Set.OutDir = filepath.Join(d, "Astronator")
				break
			}
		}
	}
	a.notify()
	a.mu.Unlock()
	if k == 1 {
		a.logf("ok", "Eine Datei hinzugefügt")
	} else {
		a.logf("ok", "%d Dateien hinzugefügt", k)
	}
	a.autosave()
	return nil
}

type project struct {
	App     string
	Version string
	Set     Settings
	Frames  []*Frame
}

func (a *App) saveProject(p string) error {
	a.mu.Lock()
	b, err := json.MarshalIndent(project{appName, appVersion, a.Set, a.Frames}, "", " ")
	a.mu.Unlock()
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

const projExt = ".astronator"

// auch Projekte der ersten Versionen (.fapp) bleiben lesbar
func isProj(p string) bool {
	e := filepath.Ext(p)
	return strings.EqualFold(e, projExt) || strings.EqualFold(e, ".fapp")
}

func (a *App) autosave() {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	a.saveProject(filepath.Join(cfgDir(), "letzte-sitzung"+projExt))
}
func (a *App) loadProject(p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	pr := project{Set: defaults()}
	if err := json.Unmarshal(b, &pr); err != nil || pr.App == "" {
		return errors.New("Das ist keine gültige Projektdatei.")
	}
	pr.Set.sane()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Frames, a.Set, a.nextID = nil, pr.Set, 0
	miss := 0
	for _, f := range pr.Frames {
		if f == nil {
			continue
		}
		if _, e := os.Stat(f.Path); e != nil {
			miss++
			continue
		}
		f.Reg, f.DarkK, f.Stars, f.FWHM, f.Score, f.RMS, f.Err, f.NMatch, f.Transp, f.Cloud = "", 0, 0, 0, 0, 0, "", 0, 0, false
		a.nextID = max(a.nextID, f.ID)
		a.Frames = append(a.Frames, f)
	}
	if miss > 0 {
		a.log = append(a.log, logLine{time.Now().Format("15:04:05"), "warn", fmt.Sprintf("%d Dateien des Projekts wurden nicht mehr gefunden", miss)})
	}
	a.notify()
	return nil
}

func (a *App) run(to string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		if err := a.stepCalibrate(ctx); err != nil || to == "calibrate" {
			return err
		}
		if err := a.stepRegister(ctx); err != nil || to == "register" {
			return err
		}
		return a.stepIntegrate(ctx)
	}
}

type entry struct {
	Name string
	Dir  bool
	Size int64
	Kind string
}

func roots() []entry {
	var o []entry
	add := func(n, p string) {
		if st, e := os.Stat(p); e == nil && st.IsDir() {
			o = append(o, entry{Name: n, Dir: true, Kind: p})
		}
	}
	h, _ := os.UserHomeDir()
	add("Persönlicher Ordner", h)
	for _, d := range []string{"Bilder", "Pictures", "Dokumente", "Documents", "Downloads", "Schreibtisch", "Desktop"} {
		add(d, filepath.Join(h, d))
	}
	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			add(string(c)+":", string(c)+`:\`)
		}
	} else {
		add("Computer", "/")
		for _, g := range []string{"/media/*/*", "/run/media/*/*", "/mnt/*"} {
			m, _ := filepath.Glob(g)
			for _, p := range m {
				add(filepath.Base(p), p)
			}
		}
	}
	return o
}

func (a *App) handler(token string, quit func()) http.Handler {
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		b, err := json.Marshal(v)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Write(b)
	}
	fail := func(w http.ResponseWriter, err error) {
		code := 400
		var h httpErr
		if errors.As(err, &h) {
			code = h.code
		}
		http.Error(w, err.Error(), code)
	}
	post := func(p string, f func(r *http.Request, dec func(any) error) (any, error)) {
		mux.HandleFunc("POST "+p, func(w http.ResponseWriter, r *http.Request) {
			v, err := f(r, func(x any) error { return json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(x) })
			if err != nil {
				fail(w, err)
				return
			}
			if v == nil {
				v = map[string]bool{"ok": true}
			}
			js(w, v)
		})
	}
	idle := func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.job != "" {
			return httpErr{409, "Während einer Berechnung nicht möglich."}
		}
		return nil
	}
	sub, _ := fs.Sub(uiFS, "ui")
	files := http.FileServerFS(sub)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /lizenzen", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, n := range []string{"LIZENZEN.txt", "LICENSE"} {
			b, _ := lizenzFS.ReadFile(n)
			w.Write(b)
			fmt.Fprint(w, "\n\n")
		}
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		var d any
		if a.doc != nil {
			var h, rd []string
			for _, e := range a.doc.hist {
				h = append(h, e.name)
			}
			for _, e := range a.doc.redo {
				rd = append(rd, e.name)
			}
			d = map[string]any{"Name": a.doc.Name, "W": a.doc.im.W, "H": a.doc.im.H, "C": len(a.doc.im.P), "Rev": a.doc.rev, "Linear": a.doc.Linear, "Hist": h, "Redo": rd, "Exp": a.doc.im.Meta.Exp}
		}
		_, e := os.Stat(filepath.Join(cfgDir(), "letzte-sitzung"+projExt))
		// Dateiliste und Protokoll nur schicken, wenn sie sich geaendert haben: haelt grosse Projekte fluessig
		teil := func(v any, alt string) (any, string) {
			b, _ := json.Marshal(v)
			h := fnv.New64a()
			h.Write(b)
			k := strconv.FormatUint(h.Sum64(), 36)
			if k == alt {
				return nil, k
			}
			return json.RawMessage(b), k
		}
		fr, fk := teil(a.Frames, r.URL.Query().Get("f"))
		lg, lk := teil(a.log, r.URL.Query().Get("l"))
		var lv any
		if a.job != "" {
			if i := a.live.info(); i != nil {
				lv = i
			}
		}
		js(w, map[string]any{"FK": fk, "LK": lk, "Live": lv, "GPU": gpu.info(), "Sprache": a.sprache, "Name": appName, "Version": appVersion, "OS": runtime.GOOS, "Sep": string(os.PathSeparator), "Frames": fr, "Set": a.Set, "Job": a.job, "Prog": a.prog, "ProgTxt": a.progTxt,
			"JobErr": a.jobErr, "JobN": a.jobN, "LastJob": a.lastJob, "Log": lg, "Doc": d, "Results": a.Results, "Ver": a.ver, "HasLast": e == nil, "RefID": a.refID, "CPU": runtime.NumCPU(), "KI": kiInfo()})
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		ch := make(chan struct{}, 1)
		a.mu.Lock()
		a.subs[ch] = true
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			delete(a.subs, ch)
			a.mu.Unlock()
		}()
		fmt.Fprint(w, "data: 1\n\n")
		fl.Flush()
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ch:
				fmt.Fprint(w, "data: 1\n\n")
				fl.Flush()
				time.Sleep(120 * time.Millisecond)
			case <-tick.C:
				if _, e := fmt.Fprint(w, ": p\n\n"); e != nil {
					return
				}
				fl.Flush()
			}
		}
	})
	post("/api/settings", func(r *http.Request, dec func(any) error) (any, error) {
		if err := idle(); err != nil {
			return nil, err
		}
		a.mu.Lock()
		s := a.Set
		a.mu.Unlock()
		if err := dec(&s); err != nil {
			return nil, err
		}
		s.sane()
		a.mu.Lock()
		a.Set = s
		a.notify()
		a.mu.Unlock()
		a.autosave()
		return s, nil
	})
	post("/api/defaults", func(r *http.Request, dec func(any) error) (any, error) {
		if err := idle(); err != nil {
			return nil, err
		}
		a.mu.Lock()
		d := defaults()
		d.OutDir, d.MemGB = a.Set.OutDir, a.Set.MemGB
		a.Set = d
		a.notify()
		a.mu.Unlock()
		return nil, nil
	})
	post("/api/add", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct {
			Paths   []string
			Type    string
			Session int
		}
		if err := dec(&q); err != nil {
			return nil, err
		}
		if !slices.Contains([]string{"auto", "light", "dark", "flat", "bias", "darkflat"}, q.Type) {
			return nil, errors.New("Unbekannter Bildtyp")
		}
		return nil, a.start("Dateien einlesen", func(ctx context.Context) error { return a.add(ctx, q.Paths, q.Type, max(0, q.Session)) })
	})
	post("/api/frames", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct {
			IDs    []int
			Action string
			Value  string
			X, Y   float64
		}
		if err := dec(&q); err != nil {
			return nil, err
		}
		if err := idle(); err != nil {
			return nil, err
		}
		a.mu.Lock()
		has := map[int]bool{}
		for _, i := range q.IDs {
			has[i] = true
		}
		if q.Action == "remove" {
			a.Frames = slices.DeleteFunc(a.Frames, func(f *Frame) bool {
				if has[f.ID] && f.cal != nil {
					os.Remove(f.cal.Path)
				}
				return has[f.ID]
			})
		}
		for _, f := range a.Frames {
			if !has[f.ID] {
				continue
			}
			switch q.Action {
			case "type":
				if slices.Contains([]string{"light", "dark", "flat", "bias", "darkflat"}, q.Value) {
					f.Type = q.Value
				}
			case "session":
				f.Session, _ = strconv.Atoi(q.Value)
				f.Session = clampi(f.Session, 0, 99)
			case "filter":
				f.Filter = strings.TrimSpace(q.Value)
			case "on":
				f.On = q.Value == "1"
			case "mark":
				f.Mark = &[2]float64{q.X, q.Y}
			case "unmark":
				f.Mark = nil
			case "ref":
				a.Set.RefID = f.ID
			}
		}
		if q.Action == "noref" {
			a.Set.RefID = 0
		}
		a.notify()
		a.mu.Unlock()
		a.autosave()
		return nil, nil
	})
	post("/api/run", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ To string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		n := map[string]string{"calibrate": "Kalibrieren", "register": "Registrieren", "integrate": "Stapeln"}[q.To]
		if n == "" {
			return nil, errors.New("Unbekannter Schritt")
		}
		return nil, a.start(n, a.run(q.To))
	})
	post("/api/cancel", func(r *http.Request, dec func(any) error) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.cancel != nil {
			a.cancel()
		}
		return nil, nil
	})
	post("/api/tool", func(r *http.Request, dec func(any) error) (any, error) {
		var g Args
		if err := dec(&g); err != nil {
			return nil, err
		}
		if g.Op == "combine" {
			return nil, a.start("Kanäle kombinieren", func(ctx context.Context) error { return a.combine(ctx, g) })
		}
		return nil, a.start(toolNames[g.Op]+"", func(ctx context.Context) error { return a.applyTool(ctx, g) })
	})
	post("/api/undo", func(r *http.Request, dec func(any) error) (any, error) {
		return nil, a.start("Rückgängig", func(context.Context) error { return a.undo(false) })
	})
	post("/api/redo", func(r *http.Request, dec func(any) error) (any, error) {
		return nil, a.start("Wiederholen", func(context.Context) error { return a.undo(true) })
	})
	post("/api/open", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ Path string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		return nil, a.start("Bild öffnen", func(context.Context) error {
			im, err := loadImage(q.Path, false)
			if err != nil {
				return err
			}
			if im.CFA != nil {
				im = debayer(im, "hq")
			}
			if im.Meta.Float {
				zeroToNaN(im)
			}
			d := newDoc(a, im, filepath.Base(q.Path))
			d.Path = q.Path
			a.setDoc(d)
			return nil
		})
	})
	post("/api/save", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct {
			Path, Format string
			View         Stretch
			Stretched    bool
			Force        bool
			Split        bool
		}
		if err := dec(&q); err != nil {
			return nil, err
		}
		ext := formate[q.Format]
		if ext == "" {
			return nil, errors.New("Unbekanntes Format")
		}
		if strings.TrimSpace(filepath.Base(q.Path)) == "" || !filepath.IsAbs(q.Path) {
			return nil, errors.New("Bitte einen Dateinamen angeben.")
		}
		if !strings.EqualFold(filepath.Ext(q.Path), ext) {
			q.Path += ext
		}
		if _, e := os.Stat(q.Path); e == nil && !q.Force {
			return nil, httpErr{409, "exists"}
		}
		a.mu.Lock()
		d := a.doc
		a.mu.Unlock()
		if d == nil {
			return nil, errors.New("Kein Bild geöffnet.")
		}
		return nil, a.start("Speichern", func(context.Context) error {
			im := d.im
			if q.Stretched {
				im = gestreckt(im, q.View)
			}
			save := func(p string, im *Image) error {
				err := speichere(p, q.Format, im)
				if err == nil {
					a.logf("ok", "Gespeichert: %s", p)
				}
				return err
			}
			if q.Split && len(im.P) == 3 {
				for c, n := range []string{"R", "G", "B"} {
					if err := save(strings.TrimSuffix(q.Path, filepath.Ext(q.Path))+"_"+n+ext, &Image{W: im.W, H: im.H, P: im.P[c : c+1], Meta: im.Meta}); err != nil {
						return err
					}
				}
				return nil
			}
			return save(q.Path, im)
		})
	})
	mux.HandleFunc("GET /api/programme", func(w http.ResponseWriter, r *http.Request) {
		u := ladeProgramme()
		var g []programm
		if r.URL.Query().Get("suche") == "1" {
			g = gefunden()
		}
		js(w, map[string]any{"Programme": u.Programme, "Auto": u.Auto, "Gefunden": g})
	})
	post("/api/programme", func(r *http.Request, dec func(any) error) (any, error) {
		var u uebergabe
		if err := dec(&u); err != nil {
			return nil, err
		}
		u.pruefen()
		b, _ := json.MarshalIndent(u, "", " ")
		return u, os.WriteFile(progDatei(), b, 0o644)
	})
	post("/api/programm-neu", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ Path string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		st, err := os.Stat(q.Path)
		if err != nil || !istProgramm(q.Path, st) {
			return nil, errors.New("Das ist kein ausführbares Programm.")
		}
		return vorgabe(strings.TrimSuffix(filepath.Base(q.Path), ".exe"), []string{q.Path, "{}"}), nil
	})
	post("/api/uebergeben", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ View Stretch }
		if err := dec(&q); err != nil {
			return nil, err
		}
		a.mu.Lock()
		d := a.doc
		a.mu.Unlock()
		var ps []programm
		for _, p := range ladeProgramme().Programme {
			if p.An {
				ps = append(ps, p)
			}
		}
		return nil, a.start("Übergabe", func(ctx context.Context) error { return a.uebergeben(ctx, d, ps, q.View) })
	})
	post("/api/punkte", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct {
			N   int
			Tol float64
		}
		if err := dec(&q); err != nil {
			return nil, err
		}
		if err := idle(); err != nil {
			return nil, err
		}
		a.mu.Lock()
		d := a.doc
		a.mu.Unlock()
		if d == nil {
			return nil, errors.New("Kein Bild geöffnet.")
		}
		return punkte(d.im, clampi(q.N, 3, 40), clampf(q.Tol, .2, 20)), nil
	})
	post("/api/sprache", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ Sprache string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		if q.Sprache != "de" && q.Sprache != "en" {
			return nil, errors.New("Unbekannte Sprache")
		}
		a.mu.Lock()
		a.sprache = q.Sprache
		a.notify()
		a.mu.Unlock()
		return nil, os.WriteFile(filepath.Join(cfgDir(), "sprache"), []byte(q.Sprache), 0o644)
	})
	post("/api/project/save", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct {
			Path  string
			Force bool
		}
		if err := dec(&q); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(q.Path) {
			return nil, errors.New("Bitte einen Dateinamen angeben.")
		}
		if !strings.EqualFold(filepath.Ext(q.Path), projExt) {
			q.Path += projExt
		}
		if _, e := os.Stat(q.Path); e == nil && !q.Force {
			return nil, httpErr{409, "exists"}
		}
		if err := a.saveProject(q.Path); err != nil {
			return nil, err
		}
		a.logf("ok", "Projekt gespeichert: %s", q.Path)
		return nil, nil
	})
	post("/api/project/load", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ Path string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		if err := idle(); err != nil {
			return nil, err
		}
		if q.Path == "" {
			q.Path = filepath.Join(cfgDir(), "letzte-sitzung"+projExt)
		}
		return nil, a.loadProject(q.Path)
	})
	post("/api/mkdir", func(r *http.Request, dec func(any) error) (any, error) {
		var q struct{ Path string }
		if err := dec(&q); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(q.Path) {
			return nil, errors.New("Ungültiger Ordner")
		}
		return nil, os.Mkdir(q.Path, 0o755)
	})
	post("/api/extern", func(r *http.Request, dec func(any) error) (any, error) {
		// nur fest hinterlegte Adressen, geoeffnet im Standardprogramm des Systems
		if err := oeffneExtern("https://www.paypal.me/saschapape"); err != nil {
			return nil, errors.New("Die Seite konnte nicht geöffnet werden: paypal.me/saschapape")
		}
		return nil, nil
	})
	post("/api/quit", func(r *http.Request, dec func(any) error) (any, error) {
		time.AfterFunc(300*time.Millisecond, quit)
		return nil, nil
	})
	mux.HandleFunc("GET /api/browse", func(w http.ResponseWriter, r *http.Request) {
		d := r.URL.Query().Get("dir")
		if d == "" {
			d, _ = os.UserHomeDir()
		}
		d = filepath.Clean(d)
		for { // naechsten vorhandenen Ordner nehmen
			if st, e := os.Stat(d); e == nil && st.IsDir() || filepath.Dir(d) == d {
				break
			}
			d = filepath.Dir(d)
		}
		es, err := os.ReadDir(d)
		if err != nil {
			fail(w, fmt.Errorf("Ordner nicht lesbar: %w", err))
			return
		}
		o := []entry{}
		for _, e := range es {
			if strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "$") {
				continue
			}
			st, er := os.Stat(filepath.Join(d, e.Name()))
			if er != nil {
				continue
			}
			k := fileKind(e.Name())
			if isProj(e.Name()) {
				k = "projekt"
			}
			if r.URL.Query().Get("prog") == "1" {
				if k = ""; istProgramm(filepath.Join(d, e.Name()), st) {
					k = "programm"
				}
			}
			if st.IsDir() || k != "" {
				o = append(o, entry{e.Name(), st.IsDir(), st.Size(), k})
			}
		}
		sort.SliceStable(o, func(i, j int) bool {
			if o[i].Dir != o[j].Dir {
				return o[i].Dir
			}
			return strings.ToLower(o[i].Name) < strings.ToLower(o[j].Name)
		})
		js(w, map[string]any{"Dir": d, "Parent": filepath.Dir(d), "Entries": o, "Roots": roots()})
	})
	mux.HandleFunc("GET /api/view", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		num := func(k string) float64 {
			v, _ := strconv.ParseFloat(q.Get(k), 64)
			if v != v || v > 1e7 || v < -1e7 {
				return 0
			}
			return v
		}
		if q.Get("src") == "live" {
			// eigene Ansicht, damit die Vorschau das geoeffnete Bild nicht aus dem Speicher draengt
			im, rev := a.live.bild()
			if im == nil {
				fail(w, errors.New("Noch keine Vorschau."))
				return
			}
			c := &a.live.cache
			c.mu.Lock()
			defer c.mu.Unlock()
			st := Stretch{Set: true, Auto: true, Strength: .2, Method: "mtf"}
			if c.key != fmt.Sprint(rev) {
				c.pyr, c.key, c.spk = []*Image{im}, fmt.Sprint(rev), ""
				for h := im; h.W > 500 && h.H > 500; {
					h = half(h)
					c.pyr = append(c.pyr, h)
				}
			}
			o, err := c.render(num("x"), num("y"), clampf(num("z"), .001, 64), clampi(int(num("w")), 16, 4096), clampi(int(num("h")), 16, 4096), st, c.key)
			if err != nil {
				fail(w, err)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "no-store")
			jpeg.Encode(w, o, &jpeg.Options{Quality: 85})
			return
		}
		st := Stretch{Set: true, Auto: q.Get("auto") != "0", Strength: num("str"), Black: num("blk"), Sat: num("sat"), Contrast: num("con"), Linked: q.Get("link") == "1", Method: q.Get("mth")}
		a.view.mu.Lock()
		defer a.view.mu.Unlock()
		key, load, err := a.viewSource(q.Get("src"))
		if err == nil && q.Get("blink") == "1" {
			var m *miniIm
			if m, err = a.view.blink(key+fmt.Sprint(st), st, load); err == nil {
				var inv *Model
				a.mu.Lock()
				for _, f := range a.Frames {
					if fmt.Sprint(f.ID) == q.Get("src") && f.match != nil && f.Reg != "fehler" {
						c := *f.match.Inv
						c.DX, c.DY = 0, 0
						inv = &c
					}
				}
				a.mu.Unlock()
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Cache-Control", "no-store")
				jpeg.Encode(w, m.render(num("x"), num("y"), clampf(num("z"), .001, 64), clampi(int(num("w")), 16, 4096), clampi(int(num("h")), 16, 4096), inv), &jpeg.Options{Quality: 88})
				return
			}
		}
		if err == nil {
			err = a.view.get(key, load)
		}
		if err != nil {
			fail(w, err)
			return
		}
		z := clampf(num("z"), .001, 64)
		out := func(im image.Image) {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "no-store")
			g := 92
			if q.Get("schnell") == "1" { // waehrend des Ziehens zaehlt Tempo
				g = 70
			}
			jpeg.Encode(w, im, &jpeg.Options{Quality: g})
		}
		im, err := a.view.render(num("x"), num("y"), z, clampi(int(num("w")), 16, 4096), clampi(int(num("h")), 16, 4096), st, fmt.Sprint(st))
		if err != nil {
			fail(w, err)
			return
		}
		out(im)
	})
	mux.HandleFunc("GET /api/hist", func(w http.ResponseWriter, r *http.Request) {
		a.view.mu.Lock()
		defer a.view.mu.Unlock()
		js(w, a.view.hist())
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Nur das eigene Fenster darf zugreifen: Host-Pruefung (DNS-Rebinding) und Sitzungsschluessel
		h, _, _ := net.SplitHostPort(r.Host)
		if h != "127.0.0.1" {
			http.Error(w, "nicht erlaubt", 403)
			return
		}
		if r.URL.Path == "/start" && r.URL.Query().Get("k") == token {
			http.SetCookie(w, &http.Cookie{Name: "fapp" + strings.TrimPrefix(r.Host, "127.0.0.1:"), Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			// Kein HTTP-Redirect: das strikte Cookie wird bei Fremdstart sonst nicht mitgesendet
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><meta http-equiv="refresh" content="0;url=/"><body style="background:#101215">`)
			return
		}
		c, err := r.Cookie("fapp" + strings.TrimPrefix(r.Host, "127.0.0.1:"))
		if err != nil || c.Value != token {
			http.Error(w, "Bitte das Programm neu starten und dieses Fenster schließen.", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *App) viewSource(src string) (string, func() (*Image, error), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if src == "doc" {
		if a.doc == nil {
			return "", nil, errors.New("Kein Bild geöffnet.")
		}
		d := a.doc.im
		return fmt.Sprint("doc", a.doc.rev), func() (*Image, error) { return d, nil }, nil
	}
	if src == "prev" {
		if a.doc == nil || len(a.doc.hist) == 0 {
			return "", nil, errors.New("Es gibt noch keinen vorherigen Schritt.")
		}
		st := a.doc.hist[len(a.doc.hist)-1].st
		return "prev" + st.Path, st.load, nil
	}
	id, _ := strconv.Atoi(src)
	for _, f := range a.Frames {
		if f.ID == id {
			cal, p, mode := f.cal, f.Path, a.Set.Bayer
			key := fmt.Sprint("f", id, f.calKey, mode)
			return key, func() (*Image, error) {
				var im *Image
				var err error
				if cal != nil {
					im, err = cal.load()
				} else {
					if im, err = loadImage(p, false); err == nil {
						a.overrideCFA(im)
					}
				}
				if err != nil {
					return nil, err
				}
				return debayer(im, "bilinear"), nil
			}, nil
		}
	}
	return "", nil, errors.New("Bild nicht gefunden.")
}

func main() {
	gpuHauptprogramm()
	runtime.LockOSThread() // das Fenster braucht den Hauptthread
	noWin := slices.Contains(os.Args, "--kein-fenster")
	a := &App{Set: defaults(), subs: map[chan struct{}]bool{}}
	if err := a.newTmp(); err != nil {
		fmt.Fprintln(os.Stderr, "Zwischenspeicher nicht beschreibbar:", err)
		os.Exit(1)
	}
	if b, err := os.ReadFile(filepath.Join(cfgDir(), "sprache")); err == nil && (string(b) == "de" || string(b) == "en") {
		a.sprache = string(b)
	}
	if a.sprache == "" { // Vorgabe aus der Systemsprache; unter Windows entscheidet die Oberflaeche
		for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
			if v := os.Getenv(k); v != "" && runtime.GOOS != "windows" {
				if a.sprache = "en"; strings.HasPrefix(v, "de") {
					a.sprache = "de"
				}
				break
			}
		}
	}
	go func() { // Grafikkarte suchen, ohne den Start aufzuhalten
		gpu.mu.Lock()
		gpu.starten()
		gpu.mu.Unlock()
		a.mu.Lock()
		a.notify()
		a.mu.Unlock()
	}()
	defer gpu.ende()
	t := make([]byte, 16)
	rand.Read(t)
	token := hex.EncodeToString(t)
	addr := "127.0.0.1:0"
	if p := os.Getenv("ASTRONATOR_PORT"); p != "" {
		addr = "127.0.0.1:" + p
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	done := make(chan struct{})
	var once atomic.Bool
	quit := func() {
		if once.CompareAndSwap(false, true) {
			close(done)
		}
	}
	for _, p := range os.Args[1:] { // Projekt per Doppelklick geoeffnet
		if isProj(p) {
			if p, err := filepath.Abs(p); err == nil {
				if err := a.loadProject(p); err != nil {
					a.logf("fehler", "%s: %v", filepath.Base(p), err)
				}
			}
		} else if p == "--version" {
			fmt.Println(appName, appVersion)
			os.RemoveAll(a.tmp)
			return
		}
	}
	url := "http://" + ln.Addr().String() + "/start?k=" + token
	go http.Serve(ln, a.handler(token, quit))
	sigs(quit)
	fmt.Println(appName, appVersion)
	if noWin {
		fmt.Println(url)
	} else {
		go func() { <-done; schliesseFenster() }()
		if !zeigeFenster(url, done) {
			fmt.Fprintln(os.Stderr, "Das Programmfenster konnte nicht geöffnet werden.")
		}
		quit()
	}
	<-done
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	os.RemoveAll(a.tmp)
}
