# Target environment record

Validated in the reference environment on 2026-11-07:

- Host and architecture: x86_64, Ubuntu 24.04.4 LTS.
- Kernel and config: `7.0.3-070003-generic`; BPF, BPF syscall, BTF, and sched_ext enabled.
- BTF present: `/sys/kernel/btf/vmlinux`.
- sched_ext state/ops: `kernel_relay` loaded successfully; returned to `disabled` on cleanup.
- cgroup mode: cgroup v2.
- k3s version: v1.37.2+k3s1, single-node containerd runtime.
- CNI/backend: k3s default CNI bridge; source Pod host-veth generic XDP capture.
- clang/LLVM: clang 22.1.8; bpftool 7.9.0; libbpf 1.3.0.
- CPU and NUMA topology: 16 logical CPUs observed by the per-CPU stats map.
- Network interface and Pod veth: validated dynamically from the source Pod `eth0@if<index>` peer; never hard-code veth names.
- Reboot performed: no.

The paired benchmark runner completed a Pod-to-Pod baseline and sched_ext run with 80 fresh hint hits. On this AMD KVM guest, `LLC-load-misses` is unavailable; the validated available replacement is `l2_cache_misses_from_dc_misses`, which must be labelled as an L2-miss metric rather than an LLC metric. Its cleanup was verified to detach XDP, unregister sched_ext, delete the test Pods, and remove pinned maps.
