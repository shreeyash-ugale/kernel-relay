# SCX Direct benchmark results

## Scope

These results validate that the end-to-end handoff pipeline operates on TG.
They are not a performance claim: this is a small virtualized test fixture,
with a short request burst and no tail-latency generator. Re-run the benchmark
several times under a controlled load before comparing variants.

## Validated environment

- Host: TG-Attacker, Ubuntu 24.04.4, x86_64, KVM guest.
- Kernel: `7.0.3-070003-generic`, cgroup v2, BTF, and sched_ext available.
- Kubernetes: k3s `v1.37.2+k3s1`, single node.
- Benchmark: 40 client-to-fixture HTTP requests and ten-second perf windows.
- Perf binary: `/usr/lib/linux-tools/6.8.0-149-generic/perf`.

## Latest paired sample

Report directory: `reports/20261107T105217Z` on TG.

| Counter | Baseline CFS EEVDF | scx_direct | Change |
| --- | ---: | ---: | ---: |
| L1 data-cache load misses | 305,301 | 307,526 | +0.7% |
| L1 instruction-cache load misses | 175,272 | 177,441 | +1.2% |
| L2 misses from L1 data-cache misses | 243,478 | 243,994 | +0.2% |
| CPU migrations | 0 | 40 | +40 |
| Fresh scheduler hint hits | 0 | 80 | +80 |

The enabled run proves that XDP wrote usable hints and sched_ext consumed them.
It does not show a cache-miss improvement in this sample. The higher migration
count is expected to be investigated, not treated as a success metric.

## Counter selection

On TG, the generic `LLC-load-misses` perf alias is unsupported. The available
AMD event used here is `l2_cache_misses_from_dc_misses`. It measures L2 misses
originating from L1 data-cache misses; it is not a substitute label for an LLC
miss. Preserve the event name in every comparison.

## Reproduce

```bash
cd ~/SCX-Direct
sudo env \
  PERF_BIN=/usr/lib/linux-tools/6.8.0-149-generic/perf \
  PERF_EVENTS=L1-dcache-load-misses,L1-icache-load-misses,l2_cache_misses_from_dc_misses,cpu-migrations \
  REQUESTS=40 PERF_WINDOW_SECONDS=10 \
  ./scripts/run-benchmark.sh
sudo ./scripts/status.sh
```

Archive the resulting `baseline.perf`, `enabled.perf`, `summary.csv`,
`summary.json`, `hints.json`, `stats.json`, and `scheduler.log` before making
claims about the experiment.
