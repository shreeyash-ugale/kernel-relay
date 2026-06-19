#!/usr/bin/env bash
# Bring one benchmark condition up or down on the device under test.
#
#   sudo bench/kr-condition.sh up   CONDITION
#   sudo bench/kr-condition.sh down
#
# Conditions:
#   eevdf              default kernel scheduler, no BPF (baseline)
#   scx-nohint         improved sched_ext policy registered, workers in
#                      SCHED_EXT, no XDP or hints (sched_ext's own cost)
#   orig-nohint        same with the main-branch policy object
#   new-native-idle-localdsq
#                      new-native-idle with the original local-DSQ enqueue
#   orig-generic       main-branch objects, generic XDP (as shipped)
#   orig-native        main-branch objects, native XDP
#   new-generic-idle   improved objects, generic XDP, idle-hint policy
#   new-native-idle    improved objects, native XDP, idle-hint policy
#   new-native-sticky  improved objects, native XDP, original sticky policy
#   new-native-avoidrx improved objects, native XDP, avoid CPUs that received traffic
#
# Environment: ORIG (main-branch checkout with build/), DEV (XDP interface),
# WORKER_PATTERN (pgrep -f pattern for workload tasks), POD_IP.
#
# le_bytes output is a list of hex bytes that bpftool takes as separate words.
# shellcheck disable=SC2046
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Resolve defaults from the checkout, not $HOME: this runs under sudo.
ORIG="${ORIG:-$ROOT/../kr-orig}"
DEV="${DEV:-enp7s0}"
POD_IP="${POD_IP:-192.168.10.1}"
WORKER_PATTERN="${WORKER_PATTERN:-^nginx: worker process}"
MAP_DIR=/sys/fs/bpf/kernel-relay
STATE_DIR=/run/kr-bench
LOADER="$ROOT/build/kernel_relay_loader"
SCHEDCTL="$ROOT/bin/kernel-relay-schedctl"

[[ "$(id -u)" -eq 0 ]] || { echo "run as root" >&2; exit 1; }

le_bytes() { # value width -> space-separated little-endian hex bytes
  local value=$1 width=$2 i out=()
  for ((i = 0; i < width; i++)); do out+=("$(printf '%02x' $(( (value >> (8 * i)) & 255 )))"); done
  echo "${out[@]}"
}

workers() { pgrep -f "$WORKER_PATTERN" | sort -n; }

wait_state() {
  local want=$1 i
  for ((i = 0; i < 100; i++)); do
    [[ "$(cat /sys/kernel/sched_ext/state)" == "$want" ]] && return 0
    sleep 0.05
  done
  echo "sched_ext did not reach $want" >&2
  return 1
}

wait_link() {
  local i
  for ((i = 0; i < 100; i++)); do
    if [[ "$(cat "/sys/class/net/$DEV/operstate")" == up ]] && ping -c1 -W1 -I "$DEV" "${TG_IP:-192.168.10.2}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  echo "$DEV did not come back up" >&2
  return 1
}

configure_cpu_policy() {
  local path cpu node candidate
  for path in /sys/devices/system/cpu/cpu[0-9]*; do
    cpu="${path##*cpu}"
    node=0
    for candidate in "$path"/node[0-9]*; do
      [[ -e "$candidate" ]] || continue
      node="${candidate##*node}"
      break
    done
    # Utilization stays 0, matching scripts/run-experiment.sh.
    bpftool map update pinned "$MAP_DIR/cpu_policy" key hex $(le_bytes "$cpu" 4) \
      value hex $(le_bytes "$node" 4) 00 00 00 00 01 00 00 00 00 00 00 00
  done
}

up() {
  local condition=$1 variant xdp_mode="" hints=yes flags=0 objects token
  local -a tokens
  IFS=- read -r -a tokens <<<"$condition"
  # Grammar: eevdf | (orig|new)-(generic|native|nohint)[-(sticky|idle)] [-localdsq] [-wakesync]
  #          scx-nohint[-localdsq][-wakesync] is an alias for new-nohint.
  case "${tokens[0]}" in
    eevdf) variant=none ;;
    orig) variant=orig ;;
    new | scx) variant=new ;;
    *) echo "unknown condition $condition" >&2; exit 2 ;;
  esac
  for token in "${tokens[@]:1}"; do
    case "$token" in
      generic) xdp_mode=xdpgeneric ;;
      native) xdp_mode=xdpdrv ;;
      nohint) hints=no ;;
      sticky) ;;
      idle) flags=$((flags | 2)) ;;
      localdsq) flags=$((flags | 4)) ;;
      wakesync) flags=$((flags | 8)) ;;
      avoidrx) flags=$((flags | 16)) ;;
      *) echo "unknown condition token $token in $condition" >&2; exit 2 ;;
    esac
  done
  if [[ "$variant" == orig && "$flags" -ne 0 ]]; then
    echo "policy flags apply only to the improved objects" >&2; exit 2
  fi
  # Never stack conditions: an aborted run may have left one up.
  down
  mkdir -p "$STATE_DIR"
  echo "$condition" >"$STATE_DIR/condition"
  [[ "$variant" == none ]] && return 0

  objects="$ROOT/build"
  [[ "$variant" == orig ]] && objects="$ORIG/build"
  rm -rf "$MAP_DIR"
  mkdir -p "$MAP_DIR"

  local -a pids
  mapfile -t pids < <(workers)
  [[ ${#pids[@]} -gt 0 ]] || { echo "no workload tasks match $WORKER_PATTERN" >&2; exit 1; }

  # The XDP object defines every shared map; pin them all so the scheduler
  # reuses scheduler_config even when no hints are produced.
  bpftool prog loadall "$objects/xdp_informant.bpf.o" "$MAP_DIR/xdp" pinmaps "$MAP_DIR"
  configure_cpu_policy
  if [[ "$variant" == orig ]]; then
    bpftool map update pinned "$MAP_DIR/scheduler_config" key hex 00 00 00 00 \
      value hex 50 00 00 00 00 00 00 00
  else
    # shellcheck disable=SC2046
    bpftool map update pinned "$MAP_DIR/scheduler_config" key hex 00 00 00 00 \
      value hex 50 00 00 00 $(le_bytes "$flags" 4) 00 00 00 00 00 00 00 00
  fi
  echo "$flags" >"$STATE_DIR/flags"

  if [[ "$hints" == yes ]]; then
    local cgroup_id key
    cgroup_id="$(stat -c %i "/sys/fs/cgroup$(cut -d: -f3 "/proc/${pids[0]}/cgroup")")"
    key="$(printf '%s' "$POD_IP" | awk -F. '{printf "%02x %02x %02x %02x", $1, $2, $3, $4}')"
    bpftool prog loadall "$objects/acceptor.bpf.o" "$MAP_DIR/acceptor" \
      map name leaf_cgroup_to_workload pinned "$MAP_DIR/leaf_cgroup_to_workload" \
      map name flow_to_worker pinned "$MAP_DIR/flow_to_worker" autoattach
    # shellcheck disable=SC2086
    bpftool map update pinned "$MAP_DIR/pod_ip_to_workload" key hex $key value hex $(le_bytes "$cgroup_id" 8)
    bpftool map update pinned "$MAP_DIR/leaf_cgroup_to_workload" key hex $(le_bytes "$cgroup_id" 8) \
      value hex $(le_bytes "$cgroup_id" 8)
    echo "$cgroup_id" >"$STATE_DIR/cgroup_id"
  fi

  nohup "$LOADER" "$objects/kernel_relay_consumer.bpf.o" "$MAP_DIR" >"$STATE_DIR/loader.log" 2>&1 &
  echo $! >"$STATE_DIR/loader.pid"
  wait_state enabled
  sleep 0.2
  kill -0 "$(cat "$STATE_DIR/loader.pid")" 2>/dev/null || {
    echo "loader exited: $(cat "$STATE_DIR/loader.log")" >&2
    exit 1
  }
  "$SCHEDCTL" ext "${pids[@]}"
  printf '%s\n' "${pids[@]}" >"$STATE_DIR/pids"

  if [[ -n "$xdp_mode" ]]; then
    bpftool net attach "$xdp_mode" pinned "$MAP_DIR/xdp/xdp_informant" dev "$DEV"
    echo "$xdp_mode" >"$STATE_DIR/xdp_mode"
    wait_link
  fi
}

down() {
  # Capture first: "bpftool | grep -q" fails under pipefail when grep exits
  # early and bpftool takes SIGPIPE.
  local attached
  attached="$(bpftool net show dev "$DEV" 2>/dev/null || true)"
  if [[ "$attached" == *"$DEV"*" generic id "* ]]; then
    bpftool net detach xdpgeneric dev "$DEV" || true
  fi
  if [[ "$attached" == *"$DEV"*" driver id "* ]]; then
    bpftool net detach xdpdrv dev "$DEV" || true
    wait_link
  fi
  if [[ -f "$STATE_DIR/pids" ]]; then
    xargs -r "$SCHEDCTL" other <"$STATE_DIR/pids" 2>/dev/null || true
  fi
  # Stop every loader, not just the recorded one.
  pkill -INT -f 'build/kernel_relay_loader' 2>/dev/null || true
  [[ "$(cat /sys/kernel/sched_ext/state)" == disabled ]] || wait_state disabled
  rm -rf "$MAP_DIR" "$STATE_DIR"
}

case "${1:-}" in
  up) up "${2:?condition required}" ;;
  down) down ;;
  *) echo "usage: $0 up CONDITION | down" >&2; exit 2 ;;
esac
