#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REPORT_DIR="${REPORT_DIR:-$ROOT/reports/$(date -u +%Y%m%dT%H%M%SZ)}"
mkdir -p "$REPORT_DIR"
cleanup() {
  "$ROOT/scripts/cleanup.sh" || true
}
trap cleanup EXIT INT TERM

kubectl apply -f "$ROOT/deploy/namespace.yaml"
kubectl apply -f "$ROOT/deploy/fixture.yaml"
kubectl -n scx-direct wait --for=condition=Ready pod/scx-direct-fixture --timeout=120s

echo "fixture ready; build and start the scheduler before attaching XDP"
echo "capture report directory: $REPORT_DIR"
echo "run traffic and collect perf/trace data here"
