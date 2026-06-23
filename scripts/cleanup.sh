#!/usr/bin/env bash
# Remove pinned BPF maps. Safe to run when nothing is loaded.
set -euo pipefail

rm -rf /sys/fs/bpf/kernel-relay 2>/dev/null || true
