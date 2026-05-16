#!/usr/bin/env bash
set -euo pipefail

if [[ -x ./build/scx_direct_loader ]]; then
  pkill -TERM -f 'build/scx_direct_loader' || true
fi
kubectl -n scx-direct delete pod scx-direct-fixture --ignore-not-found=true 2>/dev/null || true
