# SCX-Direct

SCX-Direct is a Linux research prototype that records ingress packet CPU hints with generic XDP and consumes them from a sched_ext scheduler for Kubernetes workloads.

## Local development

The Go control plane builds and tests on Windows:

```powershell
go test ./...
go build -o bin/xdp-sched ./cmd/xdp-sched
```

The BPF and loader build requires Linux kernel headers/BTF, clang, bpftool, libbpf, and root privileges. Use `TG` for the Linux build and integration test; see [docs/runbook.md](docs/runbook.md).

## Linux workflow

```bash
sudo ./scripts/remote-check.sh
sudo ./scripts/install-k3s.sh
./scripts/build-bpf.sh
make -C loader
sudo ./bin/xdp-sched deploy-fixture
sudo ./scripts/run-experiment.sh
sudo ./bin/xdp-sched cleanup
```

The scheduler must be verified before XDP is attached. If the scheduler exits, cleanup detaches the test workload and returns scheduling to the kernel default. The prototype reports placement and latency measurements; it does not claim permanent CPU affinity or guarantee a performance improvement.
