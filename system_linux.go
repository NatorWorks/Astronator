// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Sascha Pape

package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// hilfsprogramm sucht die mitgelieferten Helfer neben dem Programm und im Installationsordner
func hilfsprogramm(name string) string {
	exe, _ := os.Executable()
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	d := filepath.Dir(exe)
	for _, p := range []string{filepath.Join(d, name), filepath.Join(d, "..", "lib", "astronator", name)} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// zerlege teilt eine Exec-Zeile nach den Regeln der Desktop-Dateien
func zerlege(s string) (o []string) {
	var b strings.Builder
	in, esc, da := false, false, false
	for _, r := range s {
		switch {
		case esc:
			b.WriteRune(r)
			esc = false
		case r == '\\':
			esc = true
		case r == '"':
			in = !in
			da = true
		case r == ' ' && !in:
			if da || b.Len() > 0 {
				o = append(o, b.String())
			}
			b.Reset()
			da = false
		default:
			b.WriteRune(r)
		}
	}
	if da || b.Len() > 0 {
		o = append(o, b.String())
	}
	return
}

func sucheProgramme() (o []programm) {
	h, _ := os.UserHomeDir()
	lang := strings.SplitN(os.Getenv("LANG"), "_", 2)[0]
	for _, d := range []string{filepath.Join(h, ".local/share/applications"), "/usr/local/share/applications", "/usr/share/applications", "/var/lib/flatpak/exports/share/applications", filepath.Join(h, ".local/share/flatpak/exports/share/applications"), "/var/lib/snapd/desktop/applications"} {
		fs, _ := filepath.Glob(filepath.Join(d, "*.desktop"))
		for _, p := range fs {
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			m := map[string]string{}
			teil := false
			sc := bufio.NewScanner(f)
			sc.Buffer(nil, 1<<20)
			for sc.Scan() {
				z := strings.TrimSpace(sc.Text())
				if strings.HasPrefix(z, "[") {
					teil = z == "[Desktop Entry]"
				} else if k, v, ok := strings.Cut(z, "="); ok && teil {
					m[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			f.Close()
			if m["Type"] != "Application" || m["Hidden"] == "true" || m["NoDisplay"] == "true" || m["Terminal"] == "true" || m["Exec"] == "" {
				continue
			}
			mt, n := m["MimeType"], m["Name"]
			if v := m["Name["+lang+"]"]; v != "" {
				n = v
			}
			if !strings.Contains(mt, "image/tiff") && !strings.Contains(mt, "image/fits") && !strings.Contains(mt, "application/fits") && !strings.Contains(mt, "image/x-adobe-dng") && !strings.HasSuffix(strings.ToLower(n), "nator") {
				continue
			}
			var arg []string
			datei := false
			for _, t := range zerlege(m["Exec"]) {
				switch t {
				case "%f", "%F", "%u", "%U":
					if !datei {
						arg = append(arg, "{}")
					}
					datei = true
				case "%i", "%c", "%k", "":
				default:
					arg = append(arg, strings.ReplaceAll(t, "%%", "%"))
				}
			}
			if len(arg) == 0 {
				continue
			}
			if !datei {
				arg = append(arg, "{}")
			}
			o = append(o, vorgabe(n, arg))
		}
	}
	return
}

func starteProgramm(arg []string) error {
	c := exec.Command(arg[0], arg[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // laeuft weiter, wenn Astronator beendet wird
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}
func istProgramm(p string, st os.FileInfo) bool {
	return !st.IsDir() && st.Mode()&0o111 != 0
}

// speicherGB: eingebauter Arbeitsspeicher
func speicherGB() float64 {
	b, _ := os.ReadFile("/proc/meminfo")
	for _, z := range strings.Split(string(b), "\n") {
		if f := strings.Fields(z); len(f) > 1 && f[0] == "MemTotal:" {
			k, _ := strconv.ParseFloat(f[1], 64)
			return k * 1024 / 1e9
		}
	}
	return 0
}

// frei: freier Platz in Byte, -1 wenn unbekannt
func frei(p string) float64 {
	var s syscall.Statfs_t
	if syscall.Statfs(p, &s) != nil {
		return -1
	}
	return float64(s.Bavail) * float64(s.Bsize)
}
