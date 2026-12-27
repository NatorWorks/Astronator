#!/bin/bash
# Baut dist/Astronator-Setup.exe aus der fertigen Programmdatei
set -e
cd "$(dirname "$0")"
T="-target x86_64-windows-gnu -mcpu=x86_64_v2 -O2 -s"
L="-lole32 -lshell32 -ladvapi32 -lcomctl32 -luser32 -lgdi32 -luuid -Wl,--subsystem,windows"
for f in LIESMICH LIZENZEN AENDERUNGEN; do sed 's/\r*$/\r/' ../$f.txt > $f.txt; done
sed 's/\r*$/\r/' ../LICENSE > LICENSE.txt
cp ../dist/Astronator.exe programm.bin
python3 -m ziglang rc /fo deinst.res deinst.rc
zcc $T -DDEINST setup.c deinst.res $L -o deinst.bin
python3 -m ziglang rc /fo setup.res setup.rc
zcc $T setup.c setup.res $L -o ../dist/Astronator-Setup.exe
rm -f *.res *.bin *.pdb LIESMICH.txt LIZENZEN.txt AENDERUNGEN.txt LICENSE.txt ../dist/*.pdb
