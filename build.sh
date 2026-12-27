#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-only
# Erzeugt die Programme fuer Linux und Windows samt Paketen (benoetigt Go und zig)
set -e
cd "$(dirname "$0")"
export PATH="$PWD/werkzeug:$PATH"
[ -f raw/lib/linux/libfappraw.a ] || bash raw/build_libraw.sh
mkdir -p dist
python3 -m ziglang rc /:output-format coff /:target x86_64 /fo rsrc_windows_amd64.syso paket/app.rc 2>/dev/null
export CGO_ENABLED=1 GOARCH=amd64 GOTOOLCHAIN=local GOAMD64=v2
GOOS=linux CC="zcc -target x86_64-linux-musl" CXX="zcxx -target x86_64-linux-musl" \
 go build -trimpath -ldflags '-s -w -linkmode external -extld zcxx -extldflags "-target x86_64-linux-musl -static"' -o dist/Astronator .
zcc -target x86_64-linux-gnu.2.28 -O2 -s fenster/fenster_linux.c -o dist/astronator-fenster -ldl -lpthread
zcc -target x86_64-linux-gnu.2.28 -O2 -s -Igpu/include gpu/gpu.c -o dist/astronator-gpu -ldl
[ "$1" = linux ] && exit
GOOS=windows CC="zcc -target x86_64-windows-gnu" CXX="zcxx -target x86_64-windows-gnu" \
 go build -trimpath -ldflags '-s -w -H windowsgui -linkmode external -extld zcxx -extldflags "-target x86_64-windows-gnu -Wl,--subsystem,windows"' -o dist/Astronator.exe .
bash paket/setup_bauen.sh
{ echo "#!/bin/sh"; cat paket/schreibtisch.sh; } > paket/symbol.sh  # Symbol auf dem Schreibtisch
(cd paket && nfpm package -f nfpm.yaml -p deb -t ../dist/ && nfpm package -f nfpm.yaml -p rpm -t ../dist/)
ls -la dist
