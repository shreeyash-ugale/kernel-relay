#!/usr/bin/env bash
set -euo pipefail

: "${VMLINUX_H:=build/vmlinux.h}"
mkdir -p build
if [[ ! -f "$VMLINUX_H" ]]; then
  bpftool btf dump file /sys/kernel/btf/vmlinux format c > "$VMLINUX_H"
fi
clang -target bpf -D__TARGET_ARCH_x86 -O2 -g -Wall \
  -I/usr/include -Ibuild -I./bpf -c bpf/xdp_informant.bpf.c -o build/xdp_informant.bpf.o
clang -target bpf -D__TARGET_ARCH_x86 -O2 -g -Wall \
  -I/usr/include -Ibuild -I./bpf -c bpf/acceptor.bpf.c -o build/acceptor.bpf.o
clang -target bpf -D__TARGET_ARCH_x86 -O2 -g -Wall \
  -I/usr/include -Ibuild -I./bpf -c bpf/kernel_relay_consumer.bpf.c -o build/kernel_relay_consumer.bpf.o
