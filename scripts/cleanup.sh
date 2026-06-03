#!/usr/bin/env bash
set -euo pipefail

if [[ -x ./build/kernel_relay_loader ]]; then
  pkill -TERM -f 'build/kernel_relay_loader' || true
fi
if [[ -n "${KERNEL_RELAY_XDP_DEV:-}" ]]; then
  bpftool net detach xdpgeneric dev "$KERNEL_RELAY_XDP_DEV" 2>/dev/null || true
fi
rm -rf /sys/fs/bpf/kernel-relay 2>/dev/null || true
kubectl -n kernel-relay delete pod kernel-relay-client --ignore-not-found=true 2>/dev/null || true
kubectl -n kernel-relay delete pod kernel-relay-fixture --ignore-not-found=true 2>/dev/null || true
