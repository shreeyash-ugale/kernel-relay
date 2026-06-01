# Benchmarking

Run paired baseline and sched_ext samples with:

```bash
sudo scx-direct benchmark
```

The command saves `baseline.perf`, `enabled.perf`, `summary.csv`, `summary.json`, BPF hint data, scheduler statistics, and loader logs under the configured report directory. Use event names available in `perf list` and retain the exact selected event names in published results.
