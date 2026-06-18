# SCX-Direct Kernel Relay: Connection-Aware Linux Scheduler for Kubernetes Nodes

SCX-Direct Kernel Relay is a Linux node scheduling tool for Kubernetes workloads on containerd. It combines XDP traffic telemetry, accepted TCP connection ownership, and Linux `sched_ext` to provide a CPU preference to the exact worker serving an opted-in connection.

The service is node-local. Workloads opt in with a Pod annotation, cgroup v2 supplies workload identity, and Prometheus metrics stay on localhost.

> SCX-Direct Kernel Relay changes host scheduling and network attachment state. Install it only on nodes operated by trusted administrators, and validate it in a representative environment before wider use.

## Core concepts

**CPU scheduling** decides which CPU runs a task when the task is ready to do work. The Linux kernel normally makes that decision without SCX-Direct Kernel Relay.

**XDP** is a small program that runs early when Linux receives a network packet. SCX-Direct Kernel Relay uses XDP only to observe the CPU that received a packet. It does not drop, redirect, delay, or modify the packet.

**A hint** is a short record with three values: the CPU that received recent traffic, the time of that observation, and a sequence number. A hint is associated with the worker that accepted the TCP connection, not every task in a container. It is a preference, not a command.

**sched_ext** is Linux's programmable scheduling interface. It lets SCX-Direct Kernel Relay provide a CPU preference for managed tasks while preserving the kernel's default choice as the final fallback.

**A cgroup** is the kernel identity used for a container's processes. SCX-Direct Kernel Relay uses cgroup v2 IDs to associate a scheduled task with the workload that owns its network hint.

**NUMA** describes systems where groups of CPUs have their own local memory. When a hinted CPU is busy, SCX-Direct Kernel Relay first looks for a lower-load CPU in the same NUMA node.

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

The accept hook records the application worker that owns an inbound TCP connection. XDP records the receive CPU as a short-lived hint for that worker only. When that worker wakes, the `sched_ext` policy considers a fresh hint when the CPU is below the configured threshold. Missing, stale, invalid, overloaded, or cross-CPU hints retain the kernel fallback path.

The data path maps an IPv4/TCP flow to its accepting worker key: leaf cgroup ID plus TGID. The worker key owns the latest CPU hint. Unattributed traffic and unrelated tasks remain on the default scheduling path.

## Supported platform

| Requirement | Support |
| --- | --- |
| Architecture | Linux amd64 |
| Runtime | Kubernetes with containerd CRI; k3s supported |
| Kernel | cgroup v2, BTF, `sched_ext`, generic XDP, and `bpf_loop` |
| CPU limit | At most 256 online CPUs |
| Privileges | Root plus BPF, network-admin, performance-monitoring, and scheduler capabilities |

SCX-Direct Kernel Relay manages one node. It is not a multi-node control plane or a reusable scheduling library.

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

SCX-Direct Kernel Relay reads `/etc/kernel-relay/config.yaml` by default.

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
| `xdpMode` | `generic` | `generic` (any device) or `native` (driver XDP, for example mlx5). |
| `hintPolicy` | `sticky` | `sticky` keeps a worker on its receive CPU; `idle` moves it there only when that CPU is idle. |

The service writes `hintTTL`, `cpuUtilizationThreshold`, `hintPolicy`, and the
online CPU topology into the BPF maps before the scheduler starts.

Use only interfaces approved by your operator. SCX-Direct Kernel Relay never attaches XDP to every interface or every Pod veth automatically.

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

SCX-Direct Kernel Relay adds a host-level BPF, XDP, and sched_ext control path. That
requires privileged access, a supported Linux kernel, operator-managed cleanup,
and ongoing observability.

SCX-Direct Kernel Relay is deliberately node-local and hardware-aware. Results from the
validated environment do not automatically apply to other kernels, CPUs, CNIs,
network paths, or applications. See the full [design rationale and
trade-offs](docs/design-rationale.md).

## Validation

The benchmark harness uses paired 90-second baseline and enabled windows with
duration-bound HTTP traffic. It verifies loader-before-XDP ordering and, after
each repetition, detaches XDP, unregisters `sched_ext`, removes pinned maps,
and deletes the temporary Pods.

See [benchmarking](docs/benchmarking.md) for the methodology and
[benchmark results](docs/benchmark-results.md) for the validation scope.

### Measured result

On a two-VM testbed (16-vCPU DUT running nginx, separate traffic generator),
one 30-second `wrk -t8 -c64` run per condition:

| | Requests/s | p99 | CPU busy |
| --- | ---: | ---: | ---: |
| EEVDF (no BPF) | 207.6k | 0.54 ms | 50.8% |
| Original (generic XDP) | 117.4k | 20.4 ms | 32.1% |
| Improved (native XDP, sticky) | 189.2k | 0.69 ms | 47.1% |

The improved build is **+61% throughput and -97% p99 versus the original**,
but still about 9% below EEVDF at peak.

An experimental policy, `avoidrx` (scheduler flag `1 << 4`), places wakeups on
idle CPUs that are not receiving Pod traffic instead of using the hint. It is
benchmark-only (`bench/kr-condition.sh up new-native-avoidrx`), not a daemon
`hintPolicy`. It is about 8% faster than the sticky policy and level with EEVDF at peak, equal at
fixed load, and worse at p99 with 256 connections. It does not beat EEVDF. The gain comes from the scheduler
fixes (work-conserving dispatch, wake-sync handling, native XDP), which stop
workers piling onto the few receive CPUs. The connection-aware hint itself
showed no measurable benefit on this host. Cleanup of the scheduler, XDP
links, and pinned maps is reversible. See the
[performance review](docs/performance-review.md) for methodology, equal-load
results, and caveats.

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

SCX-Direct Kernel Relay is licensed under [Apache-2.0](LICENSE). Read [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md), and the [Code of Conduct](CODE_OF_CONDUCT.md) before contributing or reporting a vulnerability.
