#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' '--- kernel ---'
uname -a
grep -E 'CONFIG_(BPF|BPF_SYSCALL|DEBUG_INFO_BTF|SCHED_CLASS_EXT)=' "/boot/config-$(uname -r)" || true
printf '%s\n' '--- sched_ext ---'
cat /sys/kernel/sched_ext/state 2>/dev/null || true
printf '%s\n' '--- tools ---'
for tool in go clang bpftool kubectl k3s; do command -v "$tool" || true; done
printf '%s\n' '--- cgroup ---'
stat -fc %T /sys/fs/cgroup
printf '%s\n' '--- interfaces ---'
ip -br link
