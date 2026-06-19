# Performance review: external traffic on a two-VM testbed

This review re-tested SCX-Direct Kernel Relay with traffic from a separate
machine, fixed the problems it found, and measured the result with short
(30-second) runs. It is a quick engineering check, not a statistical study:
each number comes from one run.

## Testbed

| Role | Details |
| --- | --- |
| Device under test (DUT) | KVM guest, 16 vCPU AMD EPYC 7532, 1 NUMA node, Ubuntu 24.04, kernel 7.0.3, k3s v1.37.2 |
| Traffic generator (TG) | Same VM shape, kernel 6.8, `wrk` and `wrk2` |
| Link | ConnectX-6 VF (mlx5) on both sides, same L2 segment, `enp7s0` |
| DUT receive queues | 5 combined queues, IRQs pinned to CPUs 0-4 |
| Workload | nginx 1.27 in a `hostNetwork` Pod (8 workers, keepalive, no access log, no CPU limit), opted in to `SCHED_EXT` |
| Load | 8 threads, 64 persistent connections, 615-byte response |

The Pod uses the host network so that the 4-tuple XDP sees on `enp7s0` is the
same one the TCP accept hook records. With a NodePort or other DNAT path, XDP
sees the node address and port before translation and no flow ever matches.

The Pod has no CPU limit. `SCHED_EXT` tasks are not throttled by CFS bandwidth
control, so a limit (the repository fixture sets `limits.cpu: 1`) would make
any sched_ext run look faster for a reason unrelated to locality.

Power could not be measured: the guests expose no RAPL/powercap, cpufreq, or
cpuidle interface. CPU busy time is reported as the closest available proxy.

## How the earlier results were produced, and why they need care

- `scripts/run-experiment.sh` never loads the TCP acceptor and never moves a
  workload task into `SCHED_EXT`. In partial-switch mode that means the
  "enabled" sample schedules no task with Kernel Relay; it measures XDP
  overhead plus noise.
- The client is a shell loop that starts a new `curl` process, and therefore a
  new TCP connection, for every request. It measures process creation more
  than server scheduling.
- Baseline always runs before the enabled sample, and each study pairs one
  baseline with one enabled run, so ordering effects are not controlled.
- No latency, CPU utilization, or context-switch data is recorded.
- The node service (`kernel-relay daemon`) never starts the Pod controller,
  never fills `pod_ip_to_workload` or `leaf_cgroup_to_workload`, never seeds
  `cpu_policy`, and never opts tasks into `SCHED_EXT`. As shipped, it manages
  no workload.

## Problems found and fixed

### sched_ext policy (`bpf/kernel_relay_consumer.bpf.c`)

1. **Workers piled onto the receive CPUs.** Socket wakeups arrive from softirq
   with `SCX_WAKE_SYNC`, and `scx_bpf_select_cpu_dfl()` then places the worker
   on the waker's CPU: the receive CPU. With 5 RX queues on 16 CPUs, all 8
   workers competed with softirq on CPUs 0-4 while CPUs 5-15 idled. The
   fallback path now clears `SCX_WAKE_SYNC`.
2. **No work conservation.** `enqueue` put every task on the per-CPU local DSQ
   and there was no balancing, so a task stayed behind whatever ran on that
   CPU. In partial-switch mode the ext class ranks below CFS, so `ksoftirqd`
   and other CFS tasks starved queued workers for a full 20 ms slice (the p99
   was exactly `SCX_SLICE_DFL`). `enqueue` now uses the shared global DSQ, and
   a new `cpu_release` callback re-enqueues local tasks when a CFS task takes
   the CPU.
3. **Leaked idle CPUs.** `select_cpu` called `scx_bpf_select_cpu_dfl()` first
   (which claims an idle CPU) and then often overrode its choice, leaving that
   CPU marked busy with nothing sent to it. The hint is now evaluated first and
   the default picker runs only on fallback; a claimed idle CPU gets a direct
   dispatch.
4. **Per-wakeup overhead.** Every wakeup wrote a ring buffer event that nothing
   reads, and used an atomic add on a per-CPU counter. Events are now opt-in
   (`KERNEL_RELAY_FLAG_EVENTS`) and counters are plain increments.
5. **Identity mismatch.** The scheduler used `scx_bpf_task_cgroup()` (the CPU
   controller cgroup, which can be an ancestor) while the accept hook used the
   default-hierarchy cgroup. Both now use the default-hierarchy cgroup ID.
6. Hinted CPUs are checked against the task's affinity mask.

### XDP informant (`bpf/xdp_informant.bpf.c`)

- Each matching packet called `bpf_map_update_elem()` on an LRU hash, which
  allocates an element and takes the LRU lock. The hint is now refreshed in
  place, and at most once per `TTL/8` (250 us) per worker, so most packets do
  not write shared memory. A worker with several connections receives on
  several RSS CPUs, so a "write when the CPU changes" rule would still rewrite
  on nearly every packet.
- IPv4 headers with an invalid IHL are ignored.
- The accept hook prototype now matches `inet_csk_accept(sk, arg)` (Linux 6.10+).

### Node service and packaging

- New `xdpMode` setting (`generic` or `native`); native XDP avoids the generic
  path's per-packet skb handling on drivers that support it.
- `hintTTL`, `cpuUtilizationThreshold`, the new `hintPolicy`, and the online
  CPU topology are written into the BPF maps at startup. Before, `hintTTL` and
  the threshold in the config file had no effect.
- `install.sh` did not install `acceptor.bpf.o`, so the daemon failed at
  "load TCP acceptor" on an installed release. It also did not install
  `scripts/`, so `kernel-relay status`, `cleanup`, `benchmark`, and the
  systemd `ExecStop` ran a relative path that did not exist. Scripts now ship
  in the release, install to `/usr/local/lib/kernel-relay/scripts`, and are
  found relative to the executable. `install.sh` keeps an existing config.
- `cleanup.sh` now finds the informant on any interface in either XDP mode.

## Results

One 30-second run per cell, measured on the DUT with `mpstat` and
`perf stat -e context-switches,cpu-migrations` over the middle 20 seconds.
"Original" is the `main` branch objects with generic XDP; "improved" is this
branch with native XDP and the sticky policy.

### Maximum throughput (closed-loop `wrk`)

| Metric | EEVDF (no BPF) | Original | Improved | Improved vs original |
| --- | ---: | ---: | ---: | ---: |
| Requests/s | 207,649 | 117,434 | 189,242 | **+61%** |
| p50 latency | 0.28 ms | 0.39 ms | 0.32 ms | -18% |
| p99 latency | 0.54 ms | 20.37 ms | 0.69 ms | **-97%** |
| CPU busy | 50.8% | 32.1% | 47.1% | more work done |
| CPU-us per request* | 39 | 44 | 40 | -9% |
| Context switches/s | 31,398 | 11,331 | 39,944 | |

### Equal offered load (`wrk2`, fixed 60,000 requests/s)

| Metric | EEVDF (no BPF) | Original | Improved | Improved vs original |
| --- | ---: | ---: | ---: | ---: |
| p50 latency | 1.13 ms | 1.17 ms | 1.13 ms | -3% |
| p99 latency | 2.55 ms | 3.29 ms | 2.52 ms | -23% |
| p99.9 latency | 2.97 ms | 9.53 ms | 3.58 ms | **-62%** |
| CPU busy | 14.0% | 19.4% | 19.5% | no change |
| softirq share of CPU | 2.5% | 5.4% | 3.7% | -33% |
| CPU migrations/s | 25 | 10,391 | 46 | **-99.6%** |
| Context switches/s | 68,706 | 38,808 | 67,584 | +74% |

\* CPU busy x 16 CPUs / requests per second.

`perf stat` with hardware events (cycles, instructions) running system-wide
cut throughput by about 40% in this guest, so only software events were
counted.

## What improved, and what did not

- **Throughput and tail latency improved a lot over the original**, because
  the original policy stranded workers on a few receive CPUs. This comes from
  the scheduler fixes (wake-sync, global DSQ, `cpu_release`), not from the
  network hint. Short A/B checks during the work showed the same split:
  original-style local DSQ 114k req/s, global DSQ 141-144k, plus
  `cpu_release` 138-153k, plus the wake-sync fix 197-204k.
- **CPU migrations dropped by 99.6%** at equal load, back to EEVDF's level.
- **CPU utilization did not drop.** At equal load the improved build uses the
  same CPU as the original and about 5.5 points more than EEVDF. Lower
  softirq time (native XDP and fewer map writes) is offset elsewhere.
- **Context switches went up**, to EEVDF's level. The original had fewer
  switches because workers were stuck on busy CPUs and handled larger batches
  per wakeup, at the cost of latency.
- **Power** could not be measured in these guests.
- **Against the default kernel scheduler, Kernel Relay still loses** on this
  host: about 9% lower peak throughput and more CPU per request. The
  connection-aware hint showed no measurable benefit here.

## Why the hint does not help on this host

- Moving a worker onto its receive CPU (the `idle` hint policy) made peak
  throughput worse in a quick check (162k vs 197k req/s for `sticky`): the 5
  receive CPUs saturated while the rest idled. With fewer RX queues than
  CPUs, the receive CPUs are the scarcest resource.
- A hint is stored per worker process, but one worker serves many connections
  that RSS spreads across receive CPUs, so the hint flips between CPUs
  constantly. Multi-threaded servers (Go, Java, Envoy) share one TGID and one
  hint across all threads.

## Avoid-RX experiment

Hypothesis: steering wakeups away from the busiest receive CPUs beats EEVDF.
`KERNEL_RELAY_FLAG_AVOID_RX` (config flag `1 << 4`, condition token
`avoidrx`) replaces the per-flow hint with a per-CPU "received traffic
recently" timestamp (`rx_recent`, written by XDP at most once per TTL/8).
`select_cpu` takes the first idle CPU, starting at `prev_cpu`, whose timestamp
is older than the TTL, and otherwise falls back to the default picker with
`SCX_WAKE_SYNC` masked. The acceptor and flow maps are not used in this mode.

One 30-second `wrk -t8 -c64` run per condition, same host and day:

| Metric | EEVDF | Improved (sticky) | Avoid-RX |
| --- | ---: | ---: | ---: |
| Requests/s | 212,766 | 198,471 | 214,231 |
| p50 latency | 0.28 ms | 0.29 ms | 0.27 ms |
| p99 latency | 0.55 ms | 0.66 ms | 0.56 ms |
| CPU busy (mpstat) | 52.4% | 51.4% | 50.3% |
| softirq share | 4.6% | 8.0% | 3.0% |

Avoid-RX is about 8% faster than sticky and level with EEVDF (+0.7%, inside
the roughly 5% run-to-run spread: sticky measured 189k earlier and 198k
here). It closes the gap to EEVDF but does not show a win over it. The result
supports the earlier finding that the receive CPUs are the scarce resource;
the hint's flow tracking is not needed to get that benefit. With a single run
per cell, treat this as "matches EEVDF", not "beats EEVDF". `perf stat`
context-switch and migration counts were not captured for this run.

### Does it beat EEVDF anywhere?

Three more workload shapes were tried to look for a win over EEVDF, because
the peak test cannot show one (the traffic generator was 78% idle, so it is
not the limit, and EEVDF itself varied 203k to 213k between runs).

| Shape | EEVDF | Avoid-RX | Reading |
| --- | --- | --- | --- |
| `wrk2` fixed 60k req/s, CPU busy, 3 runs each | 19.9, 16.5, 16.5% | 17.4, 18.0, 16.9% | no difference |
| same, softirq share | 3.0, 2.5, 2.8% | 2.4, 2.2, 1.8% | avoid-RX lower, but total CPU is not |
| same, p99.9 latency | 2.9, 7.2, 3.1 ms | 2.9, 2.9, 2.7 ms | too few runs to claim a tail win |
| `wrk -t16 -c256`, 2 runs each, req/s | 247k, 245k | 239k, 249k | no difference |
| same, p99 latency | 1.50, 1.49 ms | 2.23, 2.27 ms | avoid-RX worse |

Conclusion: avoid-RX recovers everything the original lost and removes the
hint's cost (+82% over original, +8% over sticky at peak), but nothing
measured here shows it beating EEVDF. Both are bound by the same thing: the
closed-loop request latency, not CPU (about half the CPUs are idle). The lower
softirq share is real but is offset elsewhere. At 256 connections the shared
global queue costs tail latency that EEVDF's per-CPU queues avoid.

Ideas not tried: a per-CPU queue with work stealing instead of one global
queue for the avoid-RX path, and a scenario where EEVDF is actually
disadvantaged, such as a noisy neighbour. Sched_ext tasks rank below
CFS tasks in partial-switch mode, so that scenario needs the neighbour opted
in as well. Nothing was deleted: the acceptor and flow maps remain, and
removing them is a separate change if avoid-RX is kept.

## Recommendations

1. Treat the sched_ext fixes in this branch as required: without them the
   original policy costs about 43% of peak throughput against EEVDF on this
   host.
2. Wire the Pod controller into the daemon and opt the workload's tasks into
   `SCHED_EXT`; until then the installed service changes no scheduling.
3. Before claiming a benefit, compare against EEVDF (not only against
   "service stopped") with persistent connections, latency percentiles, and
   CPU per request.
4. The README and `docs/benchmark-results.md` now quote the numbers above
   instead of the earlier +0.7% throughput / -16.7% migrations claims.

## Reproduce

On the DUT, from this branch:

```bash
make build bpf loader && go build -o bin/kernel-relay-schedctl ./cmd/kernel-relay-schedctl
kubectl apply -f deploy/namespace.yaml -f bench/nginx-hostnet.yaml
sudo bench/kr-condition.sh up new-native-sticky    # or eevdf, orig-generic
```

On the traffic generator:

```bash
wrk -t8 -c64 -d30s --latency http://<dut-ip>:8080/
wrk2 -t8 -c64 -d30s -R60000 --latency http://<dut-ip>:8080/
```

While the load runs, on the DUT:

```bash
mpstat 20 1
sudo perf stat -a -e context-switches,cpu-migrations -- sleep 20
```

Then `sudo bench/kr-condition.sh down`. Conditions named `orig-*` need a
checkout of `main` with built objects at `../kr-orig`.
