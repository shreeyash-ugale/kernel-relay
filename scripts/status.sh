#!/usr/bin/env bash
set -euo pipefail

map_dir="${MAP_DIR:-/sys/fs/bpf/kernel-relay}"
printf 'scheduler_state=%s\n' "$(cat /sys/kernel/sched_ext/state 2>/dev/null || echo unavailable)"
printf 'maps=%s\n' "$([[ -d "$map_dir" ]] && echo present || echo clean)"
echo 'xdp:'
bpftool net show 2>/dev/null || true
echo 'pods:'
kubectl -n kernel-relay get pods 2>/dev/null || true
