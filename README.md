# SCX Direct

SCX Direct is a Linux node service that combines generic XDP traffic telemetry
with sched_ext CPU placement for opt-in Kubernetes workloads running on
containerd. It manages one node at a time, uses cgroup-v2 workload identity,
and exports node-local Prometheus metrics.

## Supported platform

Linux amd64 with cgroup v2, BTF, sched_ext, generic XDP, Kubernetes with
containerd, and a maximum of 256 online CPUs. k3s is supported through its
containerd runtime.

## Quick start

```bash
tar -xzf scx-direct_0.1.0_linux_amd64.tar.gz
sudo ./install.sh
sudoedit /etc/scx-direct/config.yaml
sudo systemctl enable --now scx-direct
sudo scx-direct check
sudo scx-direct status
```

Enable a workload explicitly:

```yaml
metadata:
  annotations:
    scx-direct.io/enabled: "true"
```

## Documentation

- [Getting started](docs/getting-started.md)
- [Architecture](docs/architecture.md)
- [Configuration](docs/configuration.md)
- [Operations](docs/operations.md)
- [Observability](docs/observability.md)
- [Benchmarking](docs/benchmarking.md)
- [Security](docs/security.md)
- [Development](docs/development.md)
- [Release process](docs/release.md)
- [Design rationale](docs/design-rationale.md)

## Development

```bash
go test ./...
make build bpf loader
```

SCX Direct is licensed under Apache-2.0. See [LICENSE](LICENSE),
[CONTRIBUTING.md](CONTRIBUTING.md), and [SECURITY.md](SECURITY.md).
