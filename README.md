# Astronator

**Deutsch** | [English](README.en.md)

Astroaufnahmen kalibrieren, registrieren, stapeln und bearbeiten, mit eingebauter KI. Für Linux und Windows, ohne Lizenzschlüssel, ohne Anmeldung, ohne Internet.

![Bearbeiten mit KI](bilder/bearbeiten-de.png)

## Was es kann

- **Laden:** RAW aller großen Kamerahersteller, FITS, TIFF, PNG und JPEG
- **Kalibrieren:** Darks, Flats, Bias und Dark-Flats, mehrere Nächte, Hotpixel
- **Ausrichten:** nach Sternen oder Komet, mit Verzeichnungskorrektur und als Mosaik
- **Stapeln:** Livestack zum Zusehen, Wolkenerkennung, Entfernen von Satellitenspuren, Gewichtung nach Qualität, Drizzle, HDR, Strichspuren
- **Astro-KI:** Entrauschen, Schärfen, Sterne trennen und vollautomatische Entwicklung, alles auf dem eigenen Computer, auf Wunsch mit Grafikkarte (Vulkan)
- **Bearbeiten:** Lichtverschmutzung mit KI oder Messpunkten entfernen, dunkle Sternkerne reparieren, Sternfarben kalibrieren, Schmalbandkanäle kombinieren und vieles mehr
- **Übergeben:** fertige Bilder direkt in RAW-Konverter und andere Programme öffnen, auch in mehrere zugleich
- **Bedienen:** Deutsch und Englisch, Dateien und Ordner per Drag & Drop

## Bilder aus dem Programm

**Livestack:** Der Stapel wächst sichtbar, während gerechnet wird.

![Livestack](bilder/livestack-de.png)

**Drag & Drop:** Dateien und ganze Ordner einfach ins Fenster ziehen.

![Drag & Drop](bilder/ablegen-de.png)

**Hintergrund entfernen:** mit KI oder über eigene Messpunkte.

![Hintergrund entfernen](bilder/messpunkte-de.png)

**Bildqualität:** Schlechte Aufnahmen erkennen und abwählen.

![Bildqualität](bilder/diagramm-de.png)

**Übergabe:** Das fertige Bild direkt in anderen Programmen öffnen.

![Übergabe](bilder/uebergabe-de.png)

## Installieren

Die fertigen Pakete stehen unter **Releases**. Benötigt wird ein 64-Bit-Prozessor von Intel oder AMD.

| System | So geht es |
|---|---|
| Debian, Ubuntu, Linux Mint | `sudo apt install ./astronator_*_amd64.deb` |
| Fedora | `sudo dnf install ./astronator-*.x86_64.rpm` |
| Windows 10/11 | `Astronator-Setup.exe` starten. Die Datei ist nicht signiert, deshalb kann SmartScreen warnen. |

Astronator läuft in seinem eigenen Fenster, nicht im Browser. Unter Linux nutzt es dafür WebKitGTK, das bei der Installation mitkommt. Unter Windows nutzt es die Microsoft-Komponente WebView2, die bei Windows 11 dabei ist und bei Windows 10 meistens auch.

Eine Kurzanleitung steht in [LIESMICH.txt](LIESMICH.txt), alle Neuerungen in [AENDERUNGEN.txt](AENDERUNGEN.txt).

## Die KI

![Vergleich](bilder/ki-vergleich-de.jpg)

*Orionnebel M 42: links der Stapel, in der Mitte ohne Sterne, rechts entrauscht.*

![Orionnebel M 42, automatisch entwickelt](bilder/m42.jpg)

*Orionnebel M 42: 8 Aufnahmen mit je 20 Sekunden (Seestar S50), mit einem Klick entwickelt.*

Die vier Netze wurden eigens für Astronator trainiert, mit simulierten Himmelsaufnahmen und dem Rauschen eigener Bilder. Fremde Fotos wurden nicht verwendet. Wie das Training abläuft, steht in [ki-training](ki-training/README.md).

Bekannte Grenzen: Sehr kleine Galaxien können für Sterne gehalten werden. Wo ein heller Stern mitten im Nebel stand, kann nach dem Entfernen ein schwacher Fleck bleiben.

## Selbst bauen

Benötigt werden Go ab 1.24, Python 3 und:

```bash
pip install ziglang nfpm
bash build.sh          # Linux und Windows
bash build.sh linux    # nur die Linux-Programmdatei
```

Die Ergebnisse liegen danach in `dist`. Gebaut wird unter Linux.

## Mithelfen

Fehlerberichte und Vorschläge sind unter **Issues** willkommen. Bitte keine Originalaufnahmen anhängen, ohne sie zu prüfen: FITS-Dateien enthalten oft die Koordinaten des Aufnahmeorts.

Wer mag, kann das Projekt [mit einem Kaffee unterstützen](https://www.paypal.me/saschapape).

## Lizenz

© 2026 Sascha Pape. Astronator ist freie Software unter der [GNU General Public License 3](LICENSE) und kommt ohne jede Gewährleistung. Beim Entwickeln wurde ein KI-Assistent eingesetzt. Alle fremden Bestandteile stehen in der [Lizenzliste](LIZENZEN.md), ihre Lizenztexte in [LIZENZEN.txt](LIZENZEN.txt). Ihre Quelltexte liegen als Archiv bei jedem Release.
