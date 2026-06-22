# Kernel Relay: IRQ CPU sizing for Kubernetes nodes

Kernel Relay is a Linux node agent for Kubernetes. It measures how much CPU a
node's network interrupts use, works out how many CPUs should take them, and
keeps opted-in workloads off those CPUs.

> Kernel Relay reads host interrupt and scheduler state and, once enforcement
> lands, will change IRQ affinity and cgroup cpusets. Install it only on nodes
> operated by trusted administrators, and validate it on a representative node
> first.

## Why

A NIC with few receive queues sends all of its interrupt and softirq work to a
few CPUs. The scheduler does not know that, so application threads share those
CPUs and every packet burst delays them. On the test node (16 vCPUs, 5 queues)
separating the interrupt CPUs from the workload CPUs raised throughput by 9%
and cut p99 latency by 22% at 85% load, and cut p99 by 38% at peak load. See the
[performance review](docs/performance-review.md) for the method, the limits,
and what did not hold up.

## Status

| Part | State |
| --- | --- |
| Network CPU meter (BPF, per CPU) | Done, validated against an idle-priority probe |
| Sizer: how many IRQ CPUs, which queue goes where | Done |
| `kernel-relay plan`: meter and recommend, apply nothing | Done |
| Node daemon: Pod watch, opt-in tracking, metrics | Done |
| Applying the split (IRQ affinity and cgroup cpusets) | Not implemented yet |

Until enforcement lands, use `plan` to see what the sizer would do on your node.

## Core concepts

**An IRQ CPU** is a CPU that takes NIC queue interrupts. Packet receive work
(hard interrupt plus network softirq) runs there.

**Network load** is the fraction of each CPU's time spent on that work. The
meter attributes it with BPF programs on the interrupt and softirq tracepoints.

**The sizer** keeps average network load per IRQ CPU near a target. It adds a
CPU when load stays high, removes one only after a long quiet period, and packs
queues across the chosen CPUs so no CPU gets more than its share.

**Opt-in** is a Pod annotation, `kernel-relay.io/enabled: "true"`. Only those
Pods are kept off the IRQ CPUs.

## How it works

```mermaid
flowchart LR
  NIC[NIC queue IRQs] --> Meter[BPF meter]
  Meter --> Sizer[Sizer]
  Sizer --> Plan[Plan: IRQ CPUs + queue placement]
  Pods[Opted-in Pods] --> Daemon[Node daemon]
  Daemon --> Plan
  Daemon --> Metrics[Prometheus on localhost]
```

Each tick the meter reports per-CPU network load and the share of interrupts
each queue took. The sizer turns that into a plan. `plan` prints it; the daemon
will apply it.

## Supported platform

| Requirement | Support |
| --- | --- |
| Architecture | Linux amd64 |
| Runtime | Kubernetes with containerd; k3s supported |
| Kernel | cgroup v2 and BTF; tracepoint BPF support |
| Privileges | Root plus BPF, performance-monitoring, network-admin and system-admin capabilities |

The `proc` meter source needs `CONFIG_IRQ_TIME_ACCOUNTING`; the BPF meter does
not. In a VM, each NIC interrupt also costs CPU time the kernel cannot see; set
`meterIRQCost` to compensate (see [configuration](docs/configuration.md)).

## Install

```bash
tar -xzf kernel-relay_0.1.0_linux_amd64.tar.gz
cd kernel-relay_0.1.0_linux_amd64
sudo ./install.sh
sudoedit /etc/kernel-relay/config.yaml
sudo kernel-relay check
sudo kernel-relay plan --for 60s
sudo systemctl enable --now kernel-relay
```

## Enable a workload

```yaml
metadata:
  annotations:
    kernel-relay.io/enabled: "true"
```

The Pod must be Ready and scheduled on the node managed by that daemon.

## Operations

```bash
sudo kernel-relay check     # validate the node and configuration
sudo kernel-relay plan      # meter and print recommendations; applies nothing
sudo kernel-relay status    # where each NIC queue interrupt runs
sudo kernel-relay cleanup   # remove pinned BPF state
```

`plan --trace file.csv` also writes the per-tick load as CSV, the format the
sizer's replay tests read.

## Observability

Prometheus text metrics are served on `127.0.0.1:9464/metrics`. See
[observability](docs/observability.md). Keep the listener local.

## Development

Go 1.25 or later, Clang, libbpf, bpftool and kernel headers.

```bash
go test ./...
make build bpf
```

CI runs Go tests, `go vet`, Staticcheck, ShellCheck and release assembly.

## Documentation

- [Getting started](docs/getting-started.md)
- [Architecture](docs/architecture.md)
- [Configuration](docs/configuration.md)
- [Operations](docs/operations.md)
- [Observability](docs/observability.md)
- [Performance review](docs/performance-review.md)
- [Benchmarking](docs/benchmarking.md)
- [Design rationale](docs/design-rationale.md)
- [Security](docs/security.md)
- [Development](docs/development.md)
- [Release process](docs/release.md)

## Contributing and security

Licensed under [Apache-2.0](LICENSE). Read [CONTRIBUTING.md](CONTRIBUTING.md),
[SECURITY.md](SECURITY.md) and the [Code of Conduct](CODE_OF_CONDUCT.md).
