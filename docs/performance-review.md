# Performance review

This review measured whether separating the CPUs that take NIC interrupts from
the CPUs that run the workload helps, and whether the meter and sizer pick the
split correctly. It is a quick engineering check, not a statistical study:
medians come from three 30-second runs.

## Testbed

| Role | Details |
| --- | --- |
| Device under test (DUT) | KVM guest, 16 vCPU AMD EPYC 7532, 1 NUMA node, Ubuntu 24.04, kernel 7.0.3, k3s v1.37 |
| Traffic generator | Same VM shape, `wrk` |
| Link | ConnectX-6 VF (mlx5) on both sides, same L2 segment, `enp7s0` |
| DUT receive queues | 5 combined queues (the hardware maximum), IRQs pinned 1:1 to CPUs 0-4 |
| Workload | nginx in a `hostNetwork` Pod, 16 workers, keepalive, no CPU limit |

Power could not be measured: the guests expose no RAPL or cpufreq interface.
`mpstat` is unreliable for CPU time on this kernel (`CONFIG_IRQ_TIME_ACCOUNTING`
is off), so CPU time is read from idle-priority spinner probes
(`kernel-relay-probe`).

## Separating IRQ CPUs from workload CPUs

- **Default:** IRQs on CPUs 0-4, 16 workers anywhere.
- **Split:** IRQs on CPUs 0-2 (queues packed 2/2/1), 13 workers pinned to CPUs 3-15.

Three rounds with the order alternated, 30 s `wrk -t16`. The neighbor is
`stress-ng --cpu 16 --cpu-load 15`; its work is bogo-ops per second. Values are
medians, ranges in brackets.

| Case | Default req/s | Split req/s | Default p99 | Split p99 | Neighbor ops/s |
| --- | --- | --- | --- | --- | --- |
| 112 connections (about 85% load) | 303.6k [293.6-309.6] | 332.2k [327.9-336.8], **+9%** | 0.82 ms [0.77-0.90] | 0.64 ms [0.63-0.68], **-22%** | - |
| 256 connections (peak) | 355.1k [349.5-366.7] | 362.6k [356.3-384.8], no real change | 1.85 ms [1.76-2.01] | 1.14 ms [1.13-1.22], **-38%** | - |
| 80 connections, neighbor free | 242.2k [240.9-244.5] | 272.6k [268.7-272.8], +12.5% | 1.90 ms [1.86-2.29] | 1.75 ms [1.51-1.75], -8% | 2731 to 1738 (-36%) |
| 80 connections, neighbor confined to CPUs 0-2 | same default | 261.2k [260.7-272.0], +8% | 1.90 ms | 0.57 ms [0.53-0.59], **-70%** | 2731 to 966 (-65%) |

What held up:

- At 85% load the gain is real: the ranges do not overlap.
- At peak, throughput is level and p99 improves by 38%.

What did not:

- The large noisy-neighbor p99 win only appears when the neighbor is confined
  to the IRQ CPUs, and that costs the neighbor 65% of its work. With the
  neighbor left free (`others.policy: share`) p99 improves by about 8%, and the
  neighbor still loses 36%.

The gain should apply where there are fewer NIC queues than cores, in a VM, with
a packet-heavy workload, about one worker per CPU, and a split sized for the
load. It will not apply on a host with a queue per core.

## The meter

The BPF meter was checked against an idle-priority probe on the static split,
where the IRQ CPUs carry network work only. `meterIRQCost` was fitted once
(1.61 us per interrupt at 112 connections) and validated at 30, 112 and 256
connections:

| Connections | Meter vs probe, on the IRQ CPUs |
| --- | --- |
| 30 | -5.1 points |
| 112 | -0.9 points |
| 256 | -2.2 points |

The three hooks cost 0.75%, 0.33% and 0.32% of one CPU at those loads, net of
the BPF statistics floor, and each hook costs 35 ns or less.

## The sizer

Replaying 40-second traces recorded on the DUT, the sizer recommends 2 IRQ CPUs
at 30 connections, 3 at 112 and 256, and 3 with 16 workers at 295k req/s, packs
the queues 2/2/1, and makes no further change after the first plan.

## An earlier approach that did not help

The first version steered each worker to the CPU that received its packets,
using an XDP hint and a sched_ext policy. After fixing its placement bugs
(+61% throughput and -97% p99 against the original), it still lost about 9% of
peak throughput to the default scheduler (189k vs 208k req/s). Placing workers
on their receive CPU was worse still (162k req/s), because with five queues on
16 CPUs the receive CPUs are the scarcest resource. That result led to the
current design, and the code was removed. It remains in the git history.

## Limits

- One testbed: a KVM guest with a VF, 16 vCPUs, 5 queues, one NUMA node.
- Three runs per case; ranges are shown so overlap is visible.
- Applying the split is not implemented in the agent. The split was applied by
  hand with `smp_affinity_list` and `taskset`.

## Reproduce

`bench/lib.sh` holds the helpers that keep one SSH session open per host.
`bench/v1-meter.sh` runs the meter-versus-probe check and measures hook cost,
and `bench/stats-floor.bpf.c` is its control program. Run `wrk -t16 -c112
--latency` against the nginx Pod from `bench/nginx-hostnet.yaml`, once with the
default IRQ placement and once with the split.
