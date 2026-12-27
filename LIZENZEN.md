# Lizenzen / Licenses

**Astronator** © 2026 Sascha Pape, [GPL-3.0-only](LICENSE), einschließlich der KI-Netze / including the AI models.

## Fremde Bestandteile in den fertigen Programmen / Third-party components in the binaries

Alle sind fest eingebaut und wurden für Astronator nicht verändert. LibRaw wird unter der LGPL 2.1 verwendet. / All are statically linked and were not modified for Astronator. LibRaw is used under the LGPL 2.1.

| Bestandteil / Component | Version | Lizenz / License | Rechteinhaber / Copyright | Zweck / Purpose | System |
|---|---|---|---|---|---|
| [LibRaw](https://www.libraw.org) | 0.22.2 | LGPL-2.1-only (wahlweise CDDL-1.0) | LibRaw LLC; Dave Coffin (dcraw); Anton Petrusevich; Alexey Danilchenko | Lesen von RAW-Dateien / reading RAW files | Linux, Windows |
| [DCB und FBDD (in LibRaw)](https://www.libraw.org) | 2010 | BSD-3-Clause | Jacek Gozdz; Luis Sanz Rodríguez | Teil von LibRaw / part of LibRaw | Linux, Windows |
| [X3F Tools (in LibRaw)](https://www.libraw.org) | 2010 | BSD-3-Clause | Roland Karlsson | Teil von LibRaw / part of LibRaw | Linux, Windows |
| [Adobe DNG SDK, Auszüge (in LibRaw)](https://www.libraw.org) | 1.4 | MIT | Adobe Systems Incorporated | Teil von LibRaw / part of LibRaw | Linux, Windows |
| [Go, Laufzeit und Standardbibliothek](https://go.dev) | 1.27.5 | BSD-3-Clause | The Go Authors | Grundlage des Programms, einschließlich golang.org/x-Teilen / program runtime, including golang.org/x parts | Linux, Windows |
| [LLVM libc++, libc++abi, libunwind](https://llvm.org) | 22.1.8 | Apache-2.0 WITH LLVM-exception | LLVM-Projekt und Mitwirkende | C++-Laufzeit / C++ runtime | Linux, Windows |
| [Zig, compiler_rt und Startcode](https://ziglang.org) | 0.17.1 | MIT | Zig contributors | Hilfsfunktionen des Compilers / compiler support functions | Linux, Windows |
| [musl libc](https://musl.libc.org) | wie in Zig 0.17.1 | MIT | Rich Felker und andere | C-Laufzeit unter Linux / C runtime on Linux | Linux |
| [mingw-w64](https://www.mingw-w64.org) | 15, wie in Zig 0.17.1 | ZPL-2.1 und Public Domain | mingw-w64-Projekt | C-Laufzeit unter Windows / C runtime on Windows | Windows |
| [winpthreads (in mingw-w64)](https://www.mingw-w64.org) | wie in Zig 0.17.1 | MIT | mingw-w64-Projekt | Threads unter Windows / threads on Windows | Windows |
| [gdtoa (in mingw-w64)](https://www.netlib.org/fp/) | 1998 ff. | SMLNJ/HPND-artig | David M. Gay, Lucent Technologies | Umwandlung von Zahlen in Text / number formatting | Windows |

Die vollständigen Lizenztexte stehen in [LIZENZEN.txt](LIZENZEN.txt) und im Programm unter „Über“. Die Quelltexte aller Bestandteile liegen als `Astronator-<Version>-fremde-Quelltexte.tar.xz` bei jedem Release.

The full license texts are in [LIZENZEN.txt](LIZENZEN.txt) and in the program under “Über”. The source code of all components is attached to each release as `Astronator-<version>-fremde-Quelltexte.tar.xz`.

## Komponenten des Betriebssystems, nicht mitgeliefert / System components, not shipped

Das Programmfenster nutzt sie so, wie sie auf dem Computer installiert sind. / The program window uses them as installed on the computer.

| Komponente / Component | Lizenz / License | System |
|---|---|---|
| WebKitGTK, GTK 3, GLib | LGPL-2.1-or-later, WebKit teilweise / partly BSD-2-Clause | Linux |
| Microsoft Edge WebView2 Runtime | Microsoft, nicht frei / proprietary | Windows |
| Vulkan-Loader und Grafiktreiber / Vulkan loader and graphics driver (optional) | Loader Apache-2.0, Treiber je nach Hersteller / driver depends on vendor | Linux, Windows |

## Nur zum Bauen oder Trainieren, nicht in den Programmen enthalten / Used only for building or training, not shipped

| Werkzeug / Tool | Lizenz / License |
|---|---|
| Zig (Compiler) | MIT |
| Go (Compiler) | BSD-3-Clause |
| nfpm (DEB, RPM) | MIT |
| PyTorch, NumPy | BSD-3-Clause |
| OpenCV | Apache-2.0 |
| Vulkan-Headers (`gpu/include`, The Khronos Group) | Apache-2.0 |
| glslang, SPIRV-Tools | BSD-3-Clause und andere / and others, Apache-2.0 |
