#!/bin/bash
# SPDX-License-Identifier: GPL-3.0-only
# Uebersetzt die GPU-Rechenprogramme (nur noetig, wenn die .comp-Dateien geaendert wurden; braucht glslang-tools und spirv-tools)
set -e
cd "$(dirname "$0")"
for s in falten formen; do
  glslangValidator -V --target-env vulkan1.0 $s.comp -o /tmp/$s.spv
  spirv-opt -O /tmp/$s.spv -o /tmp/$s.spv; spirv-val --target-env vulkan1.0 /tmp/$s.spv
  od -An -v -tx4 -w32 /tmp/$s.spv | sed 's/ \([0-9a-f]\{8\}\)/0x\1,/g' > $s.inc
done
