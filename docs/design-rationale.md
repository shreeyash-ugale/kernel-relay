# Kernel Relay design rationale

Network receive processing places packet data near the CPU handling ingress.
Kernel Relay records that CPU in XDP, maps destination Pod IP addresses to
leaf cgroup-v2 identities, and consumes fresh hints through sched_ext during
task placement.

The policy keeps hints short-lived, uses explicit workload opt-in, rejects overloaded targets, and selects a low-load CPU in the same NUMA node before using the scheduler default.

## Trade-offs

Kernel Relay trades generality for a focused node-local policy. It requires a
Linux host with sched_ext, BTF, cgroup v2, generic XDP, and root-level
capabilities. It is not portable to every Kubernetes node or operating system.

The service adds BPF maps, a sched_ext policy, and XDP attachments to the host.
Those components consume kernel resources and increase the operational surface
that an administrator must monitor and clean up during upgrades or failures.

The policy uses recent network receive CPU as a preference. Traffic locality
can improve placement for request-driven workloads, but it can also increase
CPU migrations when request handling moves between CPUs. A fresh hint confirms
the handoff occurred; it does not guarantee a cache-miss, latency, or
throughput improvement for every workload.

The two-millisecond hint lifetime reduces the chance of using old information,
but it can discard useful locality for workloads that wake later. The
same-NUMA fallback preserves memory locality where possible, but it may choose
a different CPU than the kernel would have selected without Kernel Relay.

The benchmark measures one workload pattern on one validated node. Its results
do not establish performance for other CPUs, CNIs, kernels, network paths, or
application protocols. Operators should repeat the documented protocol under
their own workload and capacity conditions before deployment.
