# Kernel Relay benchmark validation

## Scope

Kernel Relay uses paired 90-second baseline and enabled samples. Each pair
runs the same Pod-to-Pod HTTP workload with duration-bound traffic for the
complete perf window.

The validated environment is an Ubuntu 24.04.4 x86_64 KVM guest running
kernel `7.0.3-070003-generic`, k3s with containerd, cgroup v2, BTF, and
`sched_ext`. The host provides 16 online CPUs in one NUMA node.

## Validation coverage

The benchmark harness verifies:

- the sched_ext loader starts before generic XDP attaches;
- the enabled path emits fresh XDP-to-sched_ext handoffs;
- the exact supported perf event names are recorded with each sample;
- teardown detaches XDP, stops the loader, removes pinned maps, and deletes
  the temporary Pods; and
- final inspection restores the normal scheduler with no test maps or Pods.

## Reproduce

Run this on a validated Linux node after stopping the service:

~~~bash
sudo systemctl stop kernel-relay
sudo env \
  RUNS=10 \
  PERF_BIN=/usr/lib/linux-tools/6.8.0-149-generic/perf \
  PERF_EVENTS=L1-dcache-load-misses,L1-icache-load-misses,l2_cache_misses_from_dc_misses,cpu-migrations \
  PERF_WINDOW_SECONDS=90 \
  TRAFFIC_SECONDS=90 \
  ./scripts/run-study.sh
~~~

Keep raw per-run reports locally for audit and comparison in the target
environment.
