# SCX-Direct benchmark report

Record the exact kernel, k3s, clang, libbpf, CPU topology, CNI, and workload image before each run.

| Run | Scheduler | Requests/s | p50 | p99 | p99.9 | CPU migrations | Hint hits | Fallbacks |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| baseline | CFS/EEVDF | | | | | | | |
| enabled | scx_direct | | | | | | | |

Include `baseline.perf`, `enabled.perf`, `summary.csv`, `summary.json`, raw event/stat files, and the commands used to collect them. Preserve `<not supported>` rather than recording it as zero. A result is behaviorally valid when both runs complete, the enabled run records scheduler events, and cleanup restores the default scheduler; latency improvement is an experimental result, not a required threshold.
