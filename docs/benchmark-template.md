# SCX-Direct Kernel Relay benchmark report

Record the exact kernel, k3s, clang, libbpf, CPU topology, CNI, and workload image before each run.

| Run | Scheduler | Requests/s | p50 | p99 | p99.9 | CPU migrations | Hint hits | Fallbacks |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| baseline | CFS/EEVDF | | | | | | | |
| enabled | kernel_relay | | | | | | | |

Include `baseline.perf`, `enabled.perf`, `summary.csv`, `summary.json`, raw event/stat files, and the commands used to collect them. Preserve `<not supported>` rather than recording it as zero. A valid report contains completed baseline and enabled runs, scheduler events for the enabled run, and a clean post-run scheduler state.
