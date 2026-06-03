#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REPORT_DIR="${REPORT_DIR:-$ROOT/reports/$(date -u +%Y%m%dT%H%M%SZ)}"
MAP_DIR="${MAP_DIR:-/sys/fs/bpf/kernel-relay}"
PERF_BIN="${PERF_BIN:-perf}"
PERF_WINDOW_SECONDS="${PERF_WINDOW_SECONDS:-10}"
TRAFFIC_SECONDS="${TRAFFIC_SECONDS:-$PERF_WINDOW_SECONDS}"
PERF_EVENTS="${PERF_EVENTS:-L1-dcache-load-misses,L1-icache-load-misses,LLC-load-misses,cpu-migrations}"
case "$MAP_DIR" in
  /sys/fs/bpf/kernel-relay|/sys/fs/bpf/kernel-relay/*) ;;
  *) echo "refusing unsafe MAP_DIR: $MAP_DIR" >&2; exit 2 ;;
esac
mkdir -p "$REPORT_DIR"
loader=""
veth=""
cleanup() {
  if [[ -n "$loader" ]]; then sudo -n kill -INT "$loader" 2>/dev/null || true; wait "$loader" 2>/dev/null || true; fi
  if [[ -n "$veth" ]]; then sudo -n bpftool net detach xdpgeneric dev "$veth" 2>/dev/null || true; fi
  sudo -n rm -rf "$MAP_DIR" 2>/dev/null || true
  sudo -n kubectl -n kernel-relay delete pod kernel-relay-client --ignore-not-found=true --wait=false >/dev/null 2>&1 || true
  sudo -n kubectl -n kernel-relay delete pod kernel-relay-fixture --ignore-not-found=true --wait=false >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

container_id_for_pod() {
  crictl ps -o json | jq -r --arg pod "$1" '.containers[] | select(.labels["io.kubernetes.pod.name"] == $pod) | .id' | head -n 1
}

configure_cpu_policy() {
  local path cpu node candidate shift
  local -a key policy
  for path in /sys/devices/system/cpu/cpu[0-9]*; do
    cpu="${path##*cpu}"
    node=0
    for candidate in "$path"/node[0-9]*; do
      [[ -e "$candidate" ]] || continue
      node="${candidate##*node}"
      break
    done
    key=()
    for shift in 0 8 16 24; do key+=("$(printf '%02x' $(( (cpu >> shift) & 255 )))"); done
    policy=()
    for shift in 0 8 16 24; do policy+=("$(printf '%02x' $(( (node >> shift) & 255 )))"); done
    policy+=(00 00 00 00 01 00 00 00 00 00 00 00)
    bpftool map update pinned "$MAP_DIR/cpu_policy" key hex "${key[@]}" value hex "${policy[@]}"
  done
  bpftool map update pinned "$MAP_DIR/scheduler_config" key hex 00 00 00 00 value hex 50 00 00 00 00 00 00 00
}

[[ "$(id -u)" -eq 0 ]] || { echo "run as root" >&2; exit 1; }
[[ -x "$ROOT/build/kernel_relay_loader" ]] || { echo "build loader first" >&2; exit 1; }
[[ -f "$ROOT/build/xdp_informant.bpf.o" && -f "$ROOT/build/kernel_relay_consumer.bpf.o" ]] || { echo "build BPF objects first" >&2; exit 1; }
command -v "$PERF_BIN" >/dev/null || { echo "perf binary not found: $PERF_BIN" >&2; exit 1; }

kubectl apply -f "$ROOT/deploy/namespace.yaml"
kubectl apply -f "$ROOT/deploy/fixture.yaml"
kubectl -n kernel-relay wait --for=condition=Ready pod/kernel-relay-fixture --timeout=120s
kubectl apply -f "$ROOT/deploy/client.yaml"
kubectl -n kernel-relay wait --for=condition=Ready pod/kernel-relay-client --timeout=120s

rm -rf "$MAP_DIR"
mkdir -p "$MAP_DIR"
bpftool prog loadall "$ROOT/build/xdp_informant.bpf.o" "$MAP_DIR/xdp" pinmaps "$MAP_DIR"
configure_cpu_policy

client_id="$(container_id_for_pod kernel-relay-client)"
[[ -n "$client_id" ]] || { echo "could not resolve client container" >&2; exit 1; }
client_pid="$(crictl inspect "$client_id" | jq -r .info.pid)"
peer_index="$(nsenter -t "$client_pid" -n ip -o link show dev eth0 | sed -n 's/.*@if\([0-9]*\).*/\1/p')"
veth="$(ip -o link show | sed -n "s/^${peer_index}: \([^:@]*\).*/\1/p")"
target_ip="$(kubectl -n kernel-relay get pod kernel-relay-fixture -o jsonpath='{.status.podIP}')"
server_id="$(container_id_for_pod kernel-relay-fixture)"
[[ -n "$server_id" ]] || { echo "could not resolve fixture container" >&2; exit 1; }
server_pid="$(crictl inspect "$server_id" | jq -r .info.pid)"
cgroup_path="/sys/fs/cgroup$(cut -d: -f3 "/proc/$server_pid/cgroup")"
cgroup_id="$(stat -c '%i' "$cgroup_path")"
pids="$(paste -sd, "$cgroup_path/cgroup.procs")"
read -r -a key <<<"$(printf '%s' "$target_ip" | awk -F. '{printf "%02x %02x %02x %02x", $1, $2, $3, $4}')"
value=()
for shift in 0 8 16 24 32 40 48 56; do value+=("$(printf '%02x' $(( (cgroup_id >> shift) & 255 )))"); done

run_traffic() {
  local destination=$1
  kubectl -n kernel-relay exec kernel-relay-client -- sh -c "
    start=\$(date +%s); end=\$((start + $TRAFFIC_SECONDS)); requests=0; bytes=0
    while [ \$(date +%s) -lt \$end ]; do
      size=\$(curl -fsS --max-time 2 -o /dev/null -w '%{size_download}' http://$target_ip/) || continue
      requests=\$((requests + 1)); bytes=\$((bytes + size))
    done
    elapsed=\$((\$(date +%s) - start)); [ \$elapsed -gt 0 ] || elapsed=1
    requests_per_second=\$((requests / elapsed)); bytes_per_second=\$((bytes / elapsed))
    printf 'requests=%s\nbytes=%s\nelapsed_seconds=%s\nrequests_per_second=%s\nbytes_per_second=%s\n' \"\$requests\" \"\$bytes\" \"\$elapsed\" \"\$requests_per_second\" \"\$bytes_per_second\"
  " >"$destination"
}

sample_perf() {
  local destination=$1
  "$PERF_BIN" stat -x, -e "$PERF_EVENTS" -p "$pids" -- sleep "$PERF_WINDOW_SECONDS" >"$destination" 2>&1 &
  local perf_pid=$!
  run_traffic "$REPORT_DIR/${destination##*/}.traffic"
  wait "$perf_pid" || true
}

sample_perf "$REPORT_DIR/baseline.perf"

bpftool map update pinned "$MAP_DIR/pod_ip_to_workload" key hex "${key[@]}" value hex "${value[@]}"
bpftool map update pinned "$MAP_DIR/leaf_cgroup_to_workload" key hex "${value[@]}" value hex "${value[@]}"
"$ROOT/build/kernel_relay_loader" "$ROOT/build/kernel_relay_consumer.bpf.o" "$MAP_DIR" >"$REPORT_DIR/scheduler.log" 2>&1 &
loader=$!
sleep 2
[[ "$(cat /sys/kernel/sched_ext/state)" == enabled ]]
bpftool net attach xdpgeneric pinned "$MAP_DIR/xdp/xdp_informant" dev "$veth"

sample_perf "$REPORT_DIR/enabled.perf"
bpftool -j map dump pinned "$MAP_DIR/workload_traffic_hints" >"$REPORT_DIR/hints.json"
bpftool -j map dump pinned "$MAP_DIR/scheduler_stats" >"$REPORT_DIR/stats.json"
echo "fresh_hint_hits=$(jq '[.[] | select(.formatted.key == 1) | .formatted.values[].value] | add' "$REPORT_DIR/stats.json")" | tee "$REPORT_DIR/summary.txt"
echo "source_veth=$veth target_ip=$target_ip workload_cgroup=$cgroup_id" | tee -a "$REPORT_DIR/summary.txt"
fresh_hits="$(sed -n 's/^fresh_hint_hits=//p' "$REPORT_DIR/summary.txt")"
{
  echo 'run,scheduler,fresh_hint_hits,event,count,unsupported'
  for run in baseline enabled; do
    scheduler=CFS_EEVDF; [[ "$run" == enabled ]] && scheduler=kernel_relay
    hits=0; [[ "$run" == enabled ]] && hits="$fresh_hits"
    awk -F, -v run="$run" -v scheduler="$scheduler" -v fresh="$hits" 'NF >= 3 && $3 != "" { unsupported=($1 == "<not supported>"); count=unsupported ? 0 : $1; gsub(/,/, "", count); printf "%s,%s,%s,%s,%s,%s\n", run,scheduler,fresh,$3,count,unsupported }' "$REPORT_DIR/$run.perf"
  done
} >"$REPORT_DIR/summary.csv"
printf '{"fresh_hint_hits":%s,"baseline_perf":"baseline.perf","enabled_perf":"enabled.perf"}\n' "$fresh_hits" >"$REPORT_DIR/summary.json"

echo "report=$REPORT_DIR"
