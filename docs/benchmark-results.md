# Kernel Relay benchmark results

## 90-second validation study

This record contains 10 paired, 90-second measurements collected on the
validated environment. Each pair ran the same Pod-to-Pod HTTP
workload first with the default scheduler and then with Kernel Relay enabled.
Traffic ran for the complete perf window in both samples.

| Environment property | Value |
| --- | --- |
| Platform | Ubuntu 24.04.4, x86_64 KVM guest |
| Kernel | `7.0.3-070003-generic` |
| Kubernetes | k3s `v1.37.2+k3s1`, single node, containerd |
| CPU topology | 16 online CPUs, one NUMA node |
| Repetitions | 10 paired baseline/enabled samples |
| Window | 90 seconds per sample |
| Perf binary | `/usr/lib/linux-tools/6.8.0-149-generic/perf` |

The complete per-run application traffic record is available in
[traffic.csv](benchmarks/90-second-10-run-study/traffic.csv). It contains no
Pod IPs, PIDs, cgroup IDs, host names, interface names, or internal paths.

## Application traffic

These are successful HTTP application requests and response bytes per second,
not NIC line rate.

| Metric | Default scheduler, min / median / max | Kernel Relay, min / median / max | Median difference |
| --- | ---: | ---: | ---: |
| Requests/s | 231 / 233 / 235 | 229 / 231 / 232 | -0.86% |
| Response bytes/s | 142,229 / 143,630 / 144,716 | 140,903 / 142,300 / 143,049 | -0.93% |
| Fresh XDP-to-sched_ext hints | — | 41,240 / 41,649 / 41,868 | N/A |

Every enabled sample recorded fresh handoffs. A fresh handoff is the policy
event where a managed workload has a recent XDP CPU observation available to
the scheduler.

## Hardware counters

The table reports the exact perf event names captured by the host. Values are
per 90-second sample and shown as minimum / median / maximum across 10 runs.

| Perf event | Default scheduler | Kernel Relay | Median difference |
| --- | ---: | ---: | ---: |
| `L1-dcache-load-misses` | 118,492,124 / 124,590,903 / 132,595,659 | 134,416,587 / 144,296,160 / 153,106,970 | +15.82% |
| `L1-icache-load-misses` | 75,315,658 / 76,578,967 / 77,279,162 | 84,646,121 / 85,331,632 / 86,098,515 | +11.43% |
| `l2_cache_misses_from_dc_misses` | 98,411,168 / 102,968,476 / 107,030,331 | 114,592,985 / 117,980,393 / 122,966,135 | +14.58% |
| `cpu-migrations` | 13 / 19 / 25 | 15,790 / 16,204 / 16,574 | +87,489.19% |

`l2_cache_misses_from_dc_misses` is the supported AMD L2 event in this
environment. It is reported as an L2 event; it is not labelled as an LLC
event.

## Lifecycle verification

For all 10 repetitions, the benchmark required the sched_ext loader before
XDP attachment. After each enabled sample it detached XDP, terminated the
loader, removed pinned maps, and deleted the two temporary Pods. Final
inspection found sched_ext disabled, the map root absent, and no temporary Pods.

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

Keep the raw per-run reports for local audit. Publish only sanitized aggregate
artifacts such as the linked CSV and this results page.
