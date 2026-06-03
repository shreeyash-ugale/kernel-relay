#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

go test ./...
./scripts/build-bpf.sh
make -C loader
sudo ./bin/kernel-relay check
sudo ./bin/kernel-relay benchmark
sudo ./bin/kernel-relay status
test "$(cat /sys/kernel/sched_ext/state)" = disabled
test ! -e /sys/fs/bpf/kernel-relay
