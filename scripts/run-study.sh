#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNS="${RUNS:-10}"
PERF_WINDOW_SECONDS="${PERF_WINDOW_SECONDS:-90}"
TRAFFIC_SECONDS="${TRAFFIC_SECONDS:-$PERF_WINDOW_SECONDS}"
STUDY_DIR="${STUDY_DIR:-$ROOT/reports/study-$(date -u +%Y%m%dT%H%M%SZ)}"

[[ "$(id -u)" -eq 0 ]] || { echo "run as root" >&2; exit 1; }
[[ "$RUNS" -ge 1 ]] || { echo "RUNS must be positive" >&2; exit 2; }
mkdir -p "$STUDY_DIR"

{
  echo "kernel=$(uname -r)"
  echo "architecture=$(uname -m)"
  echo "started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "runs=$RUNS"
  echo "perf_window_seconds=$PERF_WINDOW_SECONDS"
  echo "traffic_seconds=$TRAFFIC_SECONDS"
  echo "perf_events=${PERF_EVENTS:-L1-dcache-load-misses,L1-icache-load-misses,LLC-load-misses,cpu-migrations}"
} >"$STUDY_DIR/manifest.txt"

echo "run,baseline_requests_per_second,baseline_bytes_per_second,enabled_requests_per_second,enabled_bytes_per_second,fresh_hint_hits" >"$STUDY_DIR/traffic.csv"
for run in $(seq 1 "$RUNS"); do
  report="$STUDY_DIR/run-$(printf '%02d' "$run")"
  echo "starting repetition $run/$RUNS" >&2
  set +e
  REPORT_DIR="$report" PERF_WINDOW_SECONDS="$PERF_WINDOW_SECONDS" TRAFFIC_SECONDS="$TRAFFIC_SECONDS" "$ROOT/scripts/run-benchmark.sh"
  benchmark_status=$?
  set -e
  for required in baseline.perf enabled.perf baseline.perf.traffic enabled.perf.traffic summary.txt summary.csv summary.json hints.json stats.json scheduler.log; do
    [[ -s "$report/$required" ]] || { echo "repetition $run missing $required" >&2; exit 1; }
  done
  [[ "$(cat /sys/kernel/sched_ext/state)" == disabled ]] || { echo "repetition $run left sched_ext enabled" >&2; exit 1; }
  if [[ "$benchmark_status" -ne 0 ]]; then
    echo "repetition $run reported exit $benchmark_status after producing a complete, clean report" >&2
  fi
  baseline_rps="$(awk -F= '$1 == "requests_per_second" { print $2 }' "$report/baseline.perf.traffic")"
  baseline_bps="$(awk -F= '$1 == "bytes_per_second" { print $2 }' "$report/baseline.perf.traffic")"
  enabled_rps="$(awk -F= '$1 == "requests_per_second" { print $2 }' "$report/enabled.perf.traffic")"
  enabled_bps="$(awk -F= '$1 == "bytes_per_second" { print $2 }' "$report/enabled.perf.traffic")"
  fresh_hits="$(sed -n 's/^fresh_hint_hits=//p' "$report/summary.txt")"
  printf '%s,%s,%s,%s,%s,%s\n' "$run" "$baseline_rps" "$baseline_bps" "$enabled_rps" "$enabled_bps" "$fresh_hits" >>"$STUDY_DIR/traffic.csv"
  kubectl -n kernel-relay wait --for=delete pod/kernel-relay-client --timeout=120s
  kubectl -n kernel-relay wait --for=delete pod/kernel-relay-fixture --timeout=120s
done

echo "completed_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >>"$STUDY_DIR/manifest.txt"
echo "study=$STUDY_DIR"
