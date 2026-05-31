# SCX-Direct

SCX-Direct is a Linux research prototype that records ingress packet CPU hints with generic XDP and consumes them from a sched_ext scheduler for Kubernetes workloads.

## Local development

The Go control plane builds and tests on Windows:

```powershell
go test ./...
go build -o bin/xdp-sched ./cmd/xdp-sched
```

The BPF and loader build requires Linux kernel headers/BTF, clang, bpftool, libbpf, and root privileges. Use `TG` for the Linux build and integration test; see [docs/runbook.md](docs/runbook.md).

Read [docs/architecture.md](docs/architecture.md) for the data flow and safety
boundaries, and [docs/benchmark-results.md](docs/benchmark-results.md) for the
validated TG results and reproduction command.

## Linux workflow

```bash
sudo ./scripts/remote-check.sh
sudo ./scripts/install-k3s.sh
./scripts/build-bpf.sh
make -C loader
sudo ./bin/xdp-sched deploy-fixture
sudo ./bin/xdp-sched benchmark
sudo ./bin/xdp-sched cleanup
```

`benchmark` writes paired baseline and sched_ext-enabled raw `perf` output plus
`summary.csv` and `summary.json` into `reports/`. Override `PERF_BIN` when the
kernel's default perf wrapper is unavailable, and override `PERF_EVENTS` only
with events reported by `perf list`. Unsupported events remain explicit in the
report; they are never converted to zero misses.

The scheduler is verified before XDP is attached. If it exits, cleanup detaches
XDP, removes pinned maps and test Pods, and returns scheduling to the kernel
default. The prototype reports placement decisions and measured counters; it
does not claim permanent CPU affinity or guarantee a performance improvement.
