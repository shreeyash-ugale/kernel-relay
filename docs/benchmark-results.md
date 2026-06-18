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

## Measured result

The in-repo harness validates the connection-to-worker-to-hint path and
teardown, but it did not produce a throughput benefit. The earlier figures
quoted here (+0.7% throughput, -16.7% CPU migrations) came from a small
validation run and are withdrawn.

The measured comparison is in the [performance review](performance-review.md):
30-second `wrk -t8 -c64` runs on a two-VM testbed with nginx on the DUT.

| Indicator | EEVDF | Original | Improved | Improved vs original |
| --- | ---: | ---: | ---: | ---: |
| Requests/s | 207.6k | 117.4k | 189.2k | **+61%** |
| p99 latency | 0.54 ms | 20.37 ms | 0.69 ms | **-97%** |

The gain comes from the scheduler fixes, not from the network hint, which
showed no measurable benefit. Peak throughput is still about 9% below EEVDF.

The experimental `avoidrx` policy reaches EEVDF's level (214k vs 213k req/s in
one run) but showed no win over it at peak, at fixed load, or at 256
connections. Details and caveats are in the performance review.

## Evaluating elsewhere

Compare against the default scheduler (not only against "service stopped") and
measure request throughput, p99 latency, migrations per request, and L2 misses
per request at the target concurrency. Results depend on the CPU, CNI path,
request work factor, connection reuse, and workload CPU profile.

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
