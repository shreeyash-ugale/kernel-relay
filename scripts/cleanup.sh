#!/usr/bin/env bash
set -euo pipefail

if [[ -x ./build/scx_direct_loader ]]; then
  pkill -TERM -f 'build/scx_direct_loader' || true
fi
if [[ -n "${SCX_DIRECT_XDP_DEV:-}" ]]; then
  bpftool net detach xdpgeneric dev "$SCX_DIRECT_XDP_DEV" 2>/dev/null || true
fi
rm -rf /sys/fs/bpf/scx-direct 2>/dev/null || true
kubectl -n scx-direct delete pod scx-direct-client --ignore-not-found=true 2>/dev/null || true
kubectl -n scx-direct delete pod scx-direct-fixture --ignore-not-found=true 2>/dev/null || true
