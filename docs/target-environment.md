# Target environment record

Measured in this reference environment:

- Host: x86_64 KVM guest, 16 vCPU AMD EPYC 7532, one NUMA node, Ubuntu 24.04.
- Kernel: `7.0.3`; BPF, BTF and cgroup v2 enabled; `CONFIG_IRQ_TIME_ACCOUNTING` not set.
- Kubernetes: k3s v1.37, single node, containerd.
- NIC: ConnectX-6 VF (mlx5), 5 combined queues, IRQs pinned 1:1 to CPUs 0-4.
- Tools: clang 22, bpftool, stress-ng, wrk.

In a guest each NIC interrupt costs extra CPU time the kernel cannot attribute;
`meterIRQCost` was fitted at 1.61 us on this host.
