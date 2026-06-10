# SCX-Direct Kernel Relay runbook

1. Run `sudo ./scripts/remote-check.sh` in the validated environment and record the output.
2. Run `sudo ./scripts/install-k3s.sh` if k3s is absent.
3. Build BPF objects with `./scripts/build-bpf.sh` and build the loader with `make -C loader`.
4. Run `sudo kernel-relay benchmark` (or `sudo ./scripts/run-benchmark.sh`). It deploys the temporary fixture/client pair, records a default-scheduler baseline, verifies sched_ext, then attaches generic XDP and records the enabled sample.
5. XDP attaches to the source client Pod's host-side veth. XDP is receive-only, so this is the ingress point for client-to-fixture traffic; a destination Pod's host veth observes the reverse direction.
6. Preserve `baseline.perf`, `enabled.perf`, `summary.csv`, `summary.json`, `hints.json`, `stats.json`, and `scheduler.log` from the report directory.
7. Run `sudo kernel-relay status` after a test. It must report `scheduler_state=disabled`, `maps=clean`, no XDP attachment, and no test Pods.

The workload identity is the leaf container cgroup-v2 inode (`/proc/<server-pid>/cgroup`), not the parent Pod slice inode. The default cleanup never uninstalls k3s. Use the documented k3s uninstall command only when the VM should be returned to its pre-test state.

## Perf event selection

The default event set is `L1-dcache-load-misses,L1-icache-load-misses,LLC-load-misses,cpu-migrations`. A virtual machine can expose L1 events while not exposing the generic LLC alias. In that case, preserve the `<not supported>` field in the raw perf output and select an available, processor-specific event deliberately, for example:

```bash
sudo PERF_BIN=/path/to/perf \
  PERF_EVENTS=L1-dcache-load-misses,L1-icache-load-misses,l2_cache_misses_from_dc_misses,cpu-migrations \
  ./scripts/run-benchmark.sh
```

`l2_cache_misses_from_dc_misses` is not interchangeable with LLC-load-misses; record its exact name and hardware semantics in the experiment report.
