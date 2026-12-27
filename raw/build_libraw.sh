#!/bin/bash
# Baut LibRaw + C-Shim statisch fuer Linux (musl) und Windows (mingw) mit zig.
set -e
cd "$(dirname "$0")"
SRCS=$(find LibRaw/src -name '*.cpp' ! -name '*_ph.cpp')
build(){ # target outdir
 mkdir -p obj/$2 lib/$2
 for f in $SRCS shim.cpp; do o=obj/$2/$(echo $f|tr '/' '_').o
  [ -f $o ] || echo "$f $o"; done | xargs -P 2 -L1 sh -c 'zcxx -target '$1' -mcpu=x86_64_v2 -O2 -w -fno-sanitize=all -DLIBRAW_NOTHREADS -DLIBRAW_NODLL -DNO_JPEG -DNO_LCMS -DNO_JASPER -ILibRaw -c $0 -o $1'
 rm -f lib/$2/libfappraw.a; python3 -m ziglang ar rcs lib/$2/libfappraw.a obj/$2/*.o
}
build x86_64-linux-musl linux
build x86_64-windows-gnu windows
ls -la lib/*/
