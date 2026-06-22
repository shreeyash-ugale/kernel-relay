# Benchmarking

Compare two placements under the same load, alternating the order across at
least three rounds so drift does not look like a gain.

1. **Default:** the NIC's IRQs at their boot placement, workload unpinned.
2. **Split:** the IRQ CPUs and queue placement from `kernel-relay plan`, with the
   workload pinned to the other CPUs.

Drive load from a second host with `wrk -t<threads> -c<connections> -d30s
--latency` and record requests per second and p99. To test a noisy neighbor, run
`stress-ng --cpu <N> --cpu-load 15` on the node and record its bogo-ops per
second too, since a lower p99 for your workload can come from taking the
neighbor's CPU.

Measure CPU with idle-priority spinners (`kernel-relay-probe`), not `mpstat`,
unless the kernel has `CONFIG_IRQ_TIME_ACCOUNTING`. `perf stat` with hardware
events can cut throughput sharply inside a VM; use software events.

`bench/v1-meter.sh` checks the meter against the probe and reports the hooks'
overhead. `bench/lib.sh` documents the settings it reads. See the
[performance review](performance-review.md) for results.
