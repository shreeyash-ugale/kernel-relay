#!/usr/bin/env bash
# Helpers for the DUT validation experiments (bench/v*.sh). Source this file
# on the operator's machine. It keeps one SSH session per host open and feeds
# it commands, because each new connection through a bastion takes seconds.
#
# Settings (environment):
#   KR_SSH      ssh client (Git Bash on Windows: /c/Windows/System32/OpenSSH/ssh.exe)
#   KR_DUT      ssh alias of the node under test          (default DUT)
#   KR_TG       ssh alias of the load generator           (default TG)
#   KR_DIR      kernel-relay build directory on the DUT   (default /tmp/kr-m1)
#   KR_NIC      NIC on the DUT                            (default enp7s0)
#   KR_URL      URL the load generator requests           (default http://192.168.10.1:8080/)
#   KR_MANIFEST nginx manifest on the DUT                 (default $KR_DIR/bench/nginx-hostnet.yaml)

KR_SSH=${KR_SSH:-ssh}
KR_DUT=${KR_DUT:-DUT}
KR_TG=${KR_TG:-TG}
KR_DIR=${KR_DIR:-/tmp/kr-m1}
KR_NIC=${KR_NIC:-enp7s0}
KR_URL=${KR_URL:-http://192.168.10.1:8080/}
KR_MANIFEST=${KR_MANIFEST:-$KR_DIR/bench/nginx-hostnet.yaml}
KR_WORK=${KR_WORK:-$(mktemp -d)}

# session_open NAME HOST: start a persistent shell on HOST.
session_open() {
  : > "$KR_WORK/$1.cmd"
  : > "$KR_WORK/$1.log"
  _kr_follow "$KR_WORK/$1.cmd" | "$KR_SSH" "$2" 'bash -s' >> "$KR_WORK/$1.log" 2>&1 &
  eval "KR_PID_$1=$!"
}

# _kr_follow FILE: stream the bytes appended to FILE. Unlike tail -f, it never
# re-reads old bytes (Git Bash's tail -f once replayed a whole command file).
_kr_follow() {
  local off=0 size
  while [[ ! -e $1.stop ]]; do
    size=$(wc -c < "$1")
    if ((size > off)); then
      tail -c +$((off + 1)) "$1" | head -c $((size - off))
      off=$size
    fi
    sleep 0.2
  done
}

# session_run NAME TIMEOUT_SECONDS COMMAND...: run COMMAND in session NAME and
# print its output once it finishes.
session_run() {
  local name=$1 timeout=$2 mark start i
  shift 2
  mark="KR-DONE-$RANDOM$RANDOM"
  start=$(wc -c < "$KR_WORK/$name.log")
  # The leading newline puts the mark at the start of a line even when the
  # command's output does not end with one.
  printf '%s\nprintf "\\n%s\\n"\n' "$*" "$mark" >> "$KR_WORK/$name.cmd"
  for ((i = 0; i < timeout * 5; i++)); do
    tail -c +$((start + 1)) "$KR_WORK/$name.log" | grep -q "^$mark" && break
    sleep 0.2
  done
  tail -c +$((start + 1)) "$KR_WORK/$name.log" | sed "/^$mark/,\$d"
  if ((i >= timeout * 5)); then
    echo "session $name: timed out after ${timeout}s" >&2
    return 1
  fi
}

session_close() {
  echo exit >> "$KR_WORK/$1.cmd"
  sleep 0.5
  : > "$KR_WORK/$1.cmd.stop"
  local pid_var="KR_PID_$1"
  kill "${!pid_var}" 2>/dev/null || true
}

# sessions_open: connect to both hosts and ship the _kr_* helpers to the DUT.
sessions_open() {
  session_open dut "$KR_DUT"
  session_open tg "$KR_TG"
  dut "$(declare -f _kr_queue_irqs _kr_set_irqs _kr_restore_irqs)" >/dev/null
  tg true >/dev/null
}

sessions_close() {
  session_close dut
  session_close tg
}

dut() { session_run dut "${KR_TIMEOUT:-120}" "$*"; }
tg() { session_run tg "${KR_TIMEOUT:-120}" "$*"; }

# wrk_run CONN SECONDS: closed-loop load from the TG; prints "rps=… p99_ms=…".
wrk_run() {
  tg "wrk -t16 -c$1 -d$2s --latency $KR_URL" | awk '
    /Requests\/sec/ { rps = $2 }
    $1 == "99%" {
      v = $2
      if (v ~ /us$/) { sub(/us$/, "", v); v /= 1000 }
      else if (v ~ /ms$/) { sub(/ms$/, "", v) }
      else if (v ~ /s$/) { sub(/s$/, "", v); v *= 1000 }
      p99 = v
    }
    END { printf "rps=%.0f p99_ms=%.2f\n", rps, p99 }'
}

# wrk_start CONN SECONDS, then wrk_wait: the same in the background, so the
# DUT can be measured while the load runs. Call wrk_wait directly, never
# inside $(...): a subshell cannot wait for the job.
wrk_start() {
  KR_WRK_OUT=$KR_WORK/wrk.$RANDOM
  (wrk_run "$1" "$2" > "$KR_WRK_OUT") &
  KR_WRK_PID=$!
}

wrk_wait() {
  wait "$KR_WRK_PID"
  cat "$KR_WRK_OUT"
}

# probe CPULIST SECONDS [EXTRA_ARGS]: SCHED_IDLE spinner busy fraction per CPU.
probe() {
  dut "sudo $KR_DIR/bin/kernel-relay-probe measure --cpus $1 --for $2s --base /tmp/kr-probe.base.json ${3:-}"
}

# probe_calibrate CPULIST: idle spin rate of CPULIST. Run on an idle node,
# shortly before probing the same CPUs.
probe_calibrate() {
  dut "sudo $KR_DIR/bin/kernel-relay-probe calibrate --cpus $1 --for 5s --base /tmp/kr-probe.base.json"
}

# set_irqs CPULIST: spread the NIC's queue IRQs round-robin over CPULIST.
set_irqs() { dut "_kr_set_irqs $KR_NIC $1"; }

# nginx_workers N: recreate the bench nginx Pod with N workers.
nginx_workers() {
  dut "sed 's/worker_processes [0-9]*;/worker_processes $1;/' $KR_MANIFEST > /tmp/kr-nginx-$1.yaml
sudo k3s kubectl -n kernel-relay delete pod kr-bench-nginx --wait=true >/dev/null 2>&1
sudo k3s kubectl apply -f /tmp/kr-nginx-$1.yaml >/dev/null && sudo k3s kubectl -n kernel-relay wait --for=condition=Ready pod/kr-bench-nginx --timeout=60s >/dev/null
sleep 1; echo NGINX workers=\$(pgrep -fc '^nginx: worker')"
}

# pin_nginx CPULIST: pin every nginx thread to CPULIST.
pin_nginx() {
  dut "for p in \$(pgrep -f '^nginx: '); do sudo taskset -apc $1 \$p >/dev/null; done; echo PINNED nginx to $1"
}

# restore_dut: the testbed's default state. Queue IRQ i on CPU i, nginx with
# 8 unpinned workers, no sched_ext scheduler.
restore_dut() {
  dut "_kr_restore_irqs $KR_NIC"
  nginx_workers 8
  dut "echo sched_ext=\$(cat /sys/kernel/sched_ext/state)"
}

# The _kr_* functions run on the DUT; sessions_open ships them there.

# _kr_queue_irqs NIC: the NIC's queue IRQs (MSI IRQs with a queue label).
_kr_queue_irqs() {
  local irq files=(/sys/class/net/"$1"/device/msi_irqs/*)
  for irq in $(printf '%s\n' "${files[@]##*/}" | sort -n); do
    grep -qE "^ *$irq:.*(comp|TxRx|Tx-Rx|input|output|rx|tx)" /proc/interrupts && echo "$irq"
  done
}

# _kr_set_irqs NIC CPULIST
_kr_set_irqs() {
  local cpus=() part i=0 irq
  for part in ${2//,/ }; do
    # shellcheck disable=SC2207
    cpus+=($(seq "${part%-*}" "${part#*-}"))
  done
  for irq in $(_kr_queue_irqs "$1"); do
    echo "${cpus[i % ${#cpus[@]}]}" | sudo tee "/proc/irq/$irq/smp_affinity_list" >/dev/null
    i=$((i + 1))
  done
  printf IRQS
  for irq in $(_kr_queue_irqs "$1"); do
    printf ' %s->%s' "$irq" "$(cat "/proc/irq/$irq/smp_affinity_list")"
  done
  echo
}

# _kr_restore_irqs NIC: queue i on CPU i, the testbed's boot state.
_kr_restore_irqs() {
  _kr_set_irqs "$1" "0-$(($(_kr_queue_irqs "$1" | wc -l) - 1))"
}
