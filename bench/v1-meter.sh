#!/usr/bin/env bash
# V1: the BPF network meter against the SCHED_IDLE probe, plus the meter's cost.
#
# Setup: the static split (queue IRQs on CPUs 0-2, 13 nginx workers pinned to
# 3-15), so the IRQ CPUs carry network work only. At 30, 112 and 256
# connections the probe measures total busy on 0-2 while the meter measures
# network busy over the same 20 s window. The probe is re-calibrated, idle,
# before each window: on a shared host the idle spin rate can drift between
# runs (up to ~15% on the DUT).
#
# meterIRQCost: each NIC interrupt also costs CPU time the kernel cannot see
# (interrupt delivery; VM exits in a guest). Unless IRQ_COST is given, a first
# 112-connection window fits it (the probe's FIT line), and the three
# validation windows then use it. Validating at 30 and 256 connections is
# out of sample.
#
# Pass, per level:
#   - accuracy: on the IRQ CPUs, meter <= probe (0.5-point noise allowance)
#     and within 8 points, averaged;
#   - cost (spec section 10): each hook <= 60 ns and all hooks <= 1% of one
#     CPU, net of the BPF-stats floor. Each hook's floor is an empty program
#     on the same tracepoint (bench/stats-floor.bpf.c). The control object is
#     loaded twice and the second copy is used: the first program on a
#     tracepoint absorbs extra stats time (~330 ns at irq_handler_exit on the
#     DUT), and the meter is never first. Raw numbers are printed as well.
# Then two throughput pairs, with and without the meter, at 256 connections.
#
# Needs: bin/kernel-relay-probe, build/meter.bpf.o and build/vmlinux.h in
# $KR_DIR on the DUT (make build bpf), plus clang and bpftool.
set -euo pipefail
# shellcheck source=bench/lib.sh
source "$(dirname "$0")/lib.sh"

IRQ_CPUS=${IRQ_CPUS:-0-2}
APP_CPUS=${APP_CPUS:-3-15}
WORKERS=${WORKERS:-13}
IRQ_COST=${IRQ_COST:-}
WINDOW=20
METER="--meter $KR_DIR/build/meter.bpf.o --nic $KR_NIC"
FLOOR=/sys/fs/bpf/kr-stats-floor

sessions_open
# shellcheck disable=SC2317  # called by the EXIT trap
cleanup() {
  dut "sudo rm -rf $FLOOR-1 $FLOOR-2"
  restore_dut
  sessions_close
}
trap cleanup EXIT

set_irqs "$IRQ_CPUS"
nginx_workers "$WORKERS"
pin_nginx "$APP_CPUS"
dut "clang -target bpf -D__TARGET_ARCH_x86 -O2 -g -I$KR_DIR/build -c $KR_DIR/bench/stats-floor.bpf.c -o /tmp/kr-stats-floor.bpf.o 2>/dev/null &&
  sudo bpftool prog loadall /tmp/kr-stats-floor.bpf.o $FLOOR-1 autoattach &&
  sudo bpftool prog loadall /tmp/kr-stats-floor.bpf.o $FLOOR-2 autoattach && echo control programs attached"

# floor_stats TAG: "TAG HOOK RUN_TIME_NS RUN_CNT" for the second copy of each
# control program (bpftool lists by ascending ID, so the last line wins).
floor_stats() {
  dut "sudo bpftool prog show | grep -A2 -E 'name f_(softirq|irq)_(entry|exit) ' |
    grep -o -E 'name f_[a-z_]+|run_time_ns [0-9]+ run_cnt [0-9]+' | paste - - |
    awk -v t=$1 '{ sub(\"^f_\", \"\", \$2); last[\$2] = \$4 \" \" \$6 } END { for (h in last) print t, h, last[h] }'"
}

# window CONN EXTRA_PROBE_ARGS: calibrate, then load at CONN while the probe
# and the meter measure the IRQ CPUs. Prints the probe output, then wrk's.
window() {
  probe_calibrate "$IRQ_CPUS" | tr '\n' ' '
  echo
  wrk_start "$1" 30
  dut sleep 5
  probe "$IRQ_CPUS" "$WINDOW" "$METER $2"
  printf "wrk: "
  wrk_wait
}

if [[ -z $IRQ_COST ]]; then
  echo "== fit meterIRQCost at 112 connections"
  fit=$(window 112 "")
  echo "$fit"
  IRQ_COST=$(echo "$fit" | sed -n 's/^FIT meterIRQCost=\([^ ]*\) .*/\1/p')
fi
echo "meterIRQCost=$IRQ_COST"

fail=0
for conn in 30 112 256; do
  echo "== $conn connections"
  before=$(floor_stats B)
  out=$(window "$conn" "--stats --irq-cost $IRQ_COST")
  after=$(floor_stats A)
  echo "$out"
  printf '%s\n' "$before" "$after" "$out" | awk -v c="$conn" '
    $1 == "B" { b_ns[$2] = $3; b_n[$2] = $4 }
    $1 == "A" { floor[$2] = ($4 > b_n[$2]) ? ($3 - b_ns[$2]) / ($4 - b_n[$2]) : 0 }
    /^AVG/ { for (i = 1; i <= NF; i++) { split($i, kv, "="); if (kv[1] == "diff") diff = kv[2] + 0 } }
    /^STAT meter_/ {
      split($3, r, "="); split($4, a, "=")
      kind = $2; sub(/^meter_/, "", kind)
      net = a[2] - floor[kind]
      printf "  %-20s raw=%5.1f ns  floor=%4.1f ns  net=%5.1f ns\n", $2, a[2], floor[kind], net
      if (net > 60) slow = slow " " $2
      raw_cpu += r[2] * a[2]; net_cpu += r[2] * net
    }
    END {
      raw_cpu /= 1e7; net_cpu /= 1e7   # ns per second -> % of one CPU
      ok = (diff <= 0.5 && diff >= -8 && slow == "" && net_cpu <= 1)
      printf "V1 %s conn: meter-probe=%+.1f points; hooks %.2f%% of a CPU net (%.2f%% raw)%s -> %s\n",
        c, diff, net_cpu, raw_cpu, (slow == "" ? "" : "; over 60 ns:" slow), (ok ? "PASS" : "FAIL")
      exit !ok
    }' || fail=1
done

echo "== throughput with and without the meter, 256 connections"
for run in 1 2; do
  echo "no meter:   $(wrk_run 256 20)"
  wrk_start 256 20
  dut "sudo $KR_DIR/bin/kernel-relay-probe measure --cpus none --for 22s --base /tmp/kr-probe.base.json $METER" >/dev/null
  printf "with meter: "
  wrk_wait
  : "$run"
done

exit "$fail"
