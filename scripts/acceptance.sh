#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

go test ./...
./scripts/build-bpf.sh
make -C loader
sudo ./bin/scx-direct check
sudo ./bin/scx-direct benchmark
sudo ./bin/scx-direct status
test "$(cat /sys/kernel/sched_ext/state)" = disabled
test ! -e /sys/fs/bpf/scx-direct
