# Kernel Relay: Kubernetes Node Scheduler using eBPF

Kernel Relay is a Linux node scheduling tool for Kubernetes workloads on containerd. It combines generic XDP traffic telemetry with Linux `sched_ext` to place managed work near the CPU that most recently handled its traffic.

The service is node-local. Workloads opt in with a Pod annotation, cgroup v2 supplies workload identity, and Prometheus metrics stay on localhost.

> Kernel Relay changes host scheduling and network attachment state. Install it only on nodes operated by trusted administrators, and validate it in a representative environment before wider use.

## Core concepts

**CPU scheduling** decides which CPU runs a task when the task is ready to do work. The Linux kernel normally makes that decision without Kernel Relay.

**XDP** is a small program that runs early when Linux receives a network packet. Kernel Relay uses XDP only to observe the CPU that received a packet. It does not drop, redirect, delay, or modify the packet.

**A hint** is a short record with three values: the CPU that received recent traffic, the time of that observation, and a sequence number. It is a preference, not a command. Kernel Relay uses a hint only when it is fresh and the selected CPU is not busy.

**sched_ext** is Linux's programmable scheduling interface. It lets Kernel Relay provide a CPU preference for managed tasks while preserving the kernel's default choice as the final fallback.

**A cgroup** is the kernel identity used for a container's processes. Kernel Relay uses cgroup v2 IDs to associate a scheduled task with the workload that owns its network hint.

**NUMA** describes systems where groups of CPUs have their own local memory. When a hinted CPU is busy, Kernel Relay first looks for a lower-load CPU in the same NUMA node.

## How it works

```mermaid
flowchart LR
  Traffic[IPv4 traffic] --> XDP[Generic XDP informant]
  XDP --> Maps[Pinned BPF maps]
  Pod[Opt-in Pod task] --> SCX[sched_ext policy]
  Maps --> SCX
  SCX --> CPU[Selected CPU or kernel fallback]
  Service[Node service] --> Maps
  Service --> Metrics[Prometheus on localhost]
```

XDP records the receive CPU as a short-lived hint. When a managed task wakes, the `sched_ext` policy uses a fresh hint when the CPU is below the configured threshold. It otherwise selects a lower-load CPU in the same NUMA node, then uses the kernel's default `sched_ext` choice. Missing, stale, invalid, and overloaded hints always retain a runnable fallback path.

The data path maps Pod IPs and container cgroups to a stable workload key. The workload key owns the latest CPU hint. This lets application containers in one Pod share network-locality data while retaining container-level cgroup identity.

## Supported platform

| Requirement | Support |
| --- | --- |
| Architecture | Linux amd64 |
| Runtime | Kubernetes with containerd CRI; k3s supported |
| Kernel | cgroup v2, BTF, `sched_ext`, generic XDP, and `bpf_loop` |
| CPU limit | At most 256 online CPUs |
| Privileges | Root plus BPF, network-admin, performance-monitoring, and scheduler capabilities |

Kernel Relay manages one node. It is not a multi-node control plane or a reusable scheduling library.

## Install

Verify the release checksum and signature before installation.

```bash
tar -xzf kernel-relay_0.1.0_linux_amd64.tar.gz
cd kernel-relay_0.1.0_linux_amd64
sudo ./install.sh
sudoedit /etc/kernel-relay/config.yaml
sudo kernel-relay check
sudo systemctl enable --now kernel-relay
sudo kernel-relay status
```

The service pins its maps, starts `sched_ext`, confirms that it is enabled, and then attaches generic XDP only to approved interfaces. Shutdown reverses that order.

## Enable a workload

Only explicitly annotated Pods are eligible:

```yaml
metadata:
  annotations:
    kernel-relay.io/enabled: "true"
```

The Pod must be Ready and scheduled on the node managed by that service instance.

## Configuration

Kernel Relay reads `/etc/kernel-relay/config.yaml` by default.

| Field | Default | Purpose |
| --- | --- | --- |
| `nodeName` | required | Kubernetes node managed by this instance. |
| `xdpInterfaces` | required | Explicit host interfaces approved for generic XDP attachment. |
| `kubeconfig` | `/etc/kubernetes/kubelet.conf` | Kubernetes client configuration. |
| `criEndpoint` | `unix:///run/containerd/containerd.sock` | containerd CRI endpoint. |
| `mapRoot` | `/sys/fs/bpf/kernel-relay` | Pinned BPF map directory. |
| `metricsAddress` | `127.0.0.1:9464` | Local Prometheus listener. |
| `reportDir` | `/var/lib/kernel-relay/reports` | Benchmark evidence directory. |
| `hintTTL` | `2ms` | Maximum age of a CPU hint. |
| `cpuUtilizationThreshold` | `80` | Busy-CPU threshold for fallback placement. |

Use only interfaces approved by your operator. Kernel Relay never attaches XDP to every interface or every Pod veth automatically.

## Operations

```bash
sudo kernel-relay check                 # validate the node
sudo kernel-relay status                # scheduler, map, and XDP state
sudo systemctl restart kernel-relay
sudo systemctl stop kernel-relay
sudo kernel-relay cleanup               # restore host state if needed
```

## Observability

Prometheus text metrics are available at `http://127.0.0.1:9464/metrics`. The service exports scheduler state, managed-workload count, hint outcome counters, and operational failure counters.

Keep the listener local. Use a controlled collector or proxy when metrics must leave the node.

## Benchmarking

Benchmarking is separate from the always-on service. Stop the service before running a paired baseline and enabled sample:

```bash
sudo systemctl stop kernel-relay
sudo kernel-relay benchmark
```

The benchmark preserves raw `perf` output, BPF hint and statistic dumps, CSV and JSON summaries, and loader logs. The validated AMD event is `l2_cache_misses_from_dc_misses`; it is an L2-miss event, not an LLC-miss alias.

See [benchmarking](docs/benchmarking.md) and [benchmark results](docs/benchmark-results.md).

## Trade-offs

Kernel Relay adds a host-level BPF, XDP, and sched_ext control path. That
requires privileged access, a supported Linux kernel, operator-managed cleanup,
and ongoing observability.

The policy favors recent network locality. It may increase CPU migrations when
traffic moves between CPUs, and a successful hint handoff does not guarantee a
cache, latency, or throughput improvement for every workload. The validation
study reports these costs alongside the measured counters.

Kernel Relay is deliberately node-local and hardware-aware. Results from the
validated environment do not automatically apply to other kernels, CPUs, CNIs,
network paths, or applications. See the full [design rationale and
trade-offs](docs/design-rationale.md).

## Validation snapshot

The validation study comprises 10 paired 90-second samples on an Ubuntu
24.04.4 x86_64 KVM guest running kernel `7.0.3-070003-generic`, k3s with
containerd, cgroup v2, BTF, and `sched_ext`. HTTP traffic ran throughout each
baseline and enabled window.

| Median across 10 samples | Default scheduler | Kernel Relay | Difference |
| --- | ---: | ---: | ---: |
| Successful HTTP requests/s | 233 | 231 | -0.86% |
| Response bytes/s | 143,630 | 142,300 | -0.93% |
| Fresh XDP-to-sched_ext handoffs | — | 41,649 | N/A |
| L1 data-cache load misses | 124,590,903 | 144,296,160 | +15.82% |
| L1 instruction-cache load misses | 76,578,967 | 85,331,632 | +11.43% |
| L2 misses from L1 data-cache misses | 102,968,476 | 117,980,393 | +14.58% |
| CPU migrations | 19 | 16,204 | +87,489.19% |

All enabled samples recorded fresh XDP-to-sched_ext handoffs. The study
verified loader-before-XDP ordering and, after every repetition, detached XDP,
unregistered `sched_ext`, removed pinned maps, and deleted temporary Pods.
The final inspection found the scheduler disabled and no test state remaining.

The complete per-run traffic record, ranges, exact event names, environment
record, and reproduction command are available in [benchmark
results](docs/benchmark-results.md) and the [target environment
record](docs/target-environment.md).

## Development

Build on a supported Linux node with Go 1.25 or later, Clang, libbpf, libelf, bpftool, and suitable kernel headers.

```bash
go test ./...
make build bpf loader
make acceptance
```

CI runs Go tests, `go vet`, Staticcheck, ShellCheck, and release assembly. Tag releases produce Linux amd64 artifacts, checksums, an SBOM, and keyless Cosign signatures.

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

## Contributing and security

Kernel Relay is licensed under [Apache-2.0](LICENSE). Read [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md), and the [Code of Conduct](CODE_OF_CONDUCT.md) before contributing or reporting a vulnerability.
