# Architecture

Kernel Relay sizes the set of CPUs that take NIC queue interrupts to the
measured network load, and keeps opted-in Pods off them.

```mermaid
flowchart LR
  IRQ[irq_handler_entry/exit, softirq tracepoints] --> BPF[meter.bpf.c]
  BPF -->|per-CPU network time| Meter[internal/meter]
  Proc[/proc/stat/] -.->|proc source| Meter
  Meter --> Sizer[internal/sizer]
  Counts[per-IRQ counts] --> Sizer
  Sizer --> Plan[Plan]
  Pods[Pod informer] --> Registry[internal/k8s Registry]
  Registry --> Daemon[daemon]
  Plan --> Daemon
  Daemon --> Metrics[Prometheus]
```

## Components

| Component | Responsibility |
| --- | --- |
| `cmd/kernel-relay` | CLI: `daemon`, `plan`, `check`, `status`, `cleanup`, `version`. |
| `internal/nic` | Finds a NIC's queue IRQs from `/sys/class/net/<dev>/device/msi_irqs` and `/sys/kernel/irq/<n>/actions`, and reads per-CPU interrupt counts. |
| `internal/irq` | Saves and restores IRQ affinity; detects irqbalance. |
| `bpf/meter.bpf.c`, `internal/meter` | Counts network time per CPU: the time spent in NIC hard interrupts and in network softirq. Samples 1 in 16 sections to keep overhead below 1% of one CPU. `meterIRQCost` adds the interrupt-delivery cost the kernel cannot see in a VM. A `proc` source reads `/proc/stat` where `CONFIG_IRQ_TIME_ACCOUNTING` is set. |
| `internal/sizer` | Pure decision function: from per-CPU load and per-queue interrupt shares it returns how many CPUs should take interrupts, which ones, and which queue goes to which. It grows fast, shrinks slowly, and enforces a minimum dwell time between changes. Queue placement is sticky, so queues move only when the imbalance exceeds `moveImbalance`. |
| `internal/topology` | Online CPUs, NUMA nodes and the NIC's NUMA node. |
| `internal/k8s`, `internal/controller` | Node-scoped Pod informer and a registry of opted-in Pods and their leaf container cgroups. |
| `internal/daemon` | Runs the informer and serves metrics. |
| `internal/metrics`, `internal/preflight` | Prometheus text metrics; non-mutating node checks. |
| `cmd/kernel-relay-probe` | Calibration tool: runs idle-priority spinners to measure true free CPU, and fits `meterIRQCost`. |

## Safety boundaries

- `plan` never writes IRQ affinity or cgroups.
- The meter's BPF programs only read tracepoint data and update per-CPU maps.
- Pinned maps live under `mapRoot` (default `/sys/fs/bpf/kernel-relay`);
  `cleanup` removes that directory and nothing else.
- Opt-in is explicit, by Pod annotation.

## Not yet implemented

Applying a plan: writing IRQ affinity for the chosen queues, creating the
cgroup cpusets that keep opted-in Pods off the IRQ CPUs, and restoring the
original state on shutdown. The `mode: sched` setting, a full-switch scheduler
variant, is reserved and not implemented.
