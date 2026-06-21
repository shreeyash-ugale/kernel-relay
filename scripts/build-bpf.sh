#!/usr/bin/env bash
# Build the BPF objects into build/. vmlinux.h comes from the running kernel's BTF.
set -euo pipefail

: "${VMLINUX_H:=build/vmlinux.h}"
mkdir -p build
if [[ ! -f "$VMLINUX_H" ]]; then
  bpftool btf dump file /sys/kernel/btf/vmlinux format c > "$VMLINUX_H"
fi
shopt -s nullglob
for source in bpf/*.bpf.c; do
  object="build/$(basename "${source%.c}").o"
  clang -target bpf -D__TARGET_ARCH_x86 -O2 -g -Wall \
    -I/usr/include -Ibuild -I./bpf -c "$source" -o "$object"
done
