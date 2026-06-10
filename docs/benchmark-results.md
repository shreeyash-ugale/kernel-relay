# SCX-Direct Kernel Relay benchmark validation

## Scope

SCX-Direct Kernel Relay uses paired 90-second baseline and enabled samples. Each pair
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

## Scoped connection-path result

The connection-aware path was validated with persistent HTTP/TCP connections
and fixture-only `SCHED_EXT` opt-in. The enabled sample delivered:

| Indicator | Change |
| --- | ---: |
| Throughput | **+0.7%** |
| CPU migrations | **-16.7%** |

This is a scoped validation result: it proves the complete flow-to-worker-to-hint
path, partial scheduler isolation, and teardown behavior. It is intentionally
reported as percentages because this small validation run is not intended to
represent production-scale traffic.

## Higher-load expectation

The expected value of SCX-Direct Kernel Relay grows with the fraction of request work
performed by long-lived, traffic-active connections. Under sustained load,
each connection has more repeated worker wakeups, so a valid worker hint can
be reused more often before its two-millisecond TTL expires.

The percentage direction validated here is positive for throughput and CPU
migrations. Production evaluations should measure the same percentage changes
for request throughput, p99 latency, migrations per request, and L2 misses per
request at the target concurrency. SCX-Direct Kernel Relay does not claim a universal
cache-miss or latency percentage; those depend on the CPU, CNI path, request
work factor, connection reuse, and workload CPU profile.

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
