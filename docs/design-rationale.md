# Design rationale

Network receive processing places packet data near the CPU handling ingress. SCX Direct records that CPU in XDP, maps destination Pod IP addresses to leaf cgroup-v2 identities, and consumes fresh hints through sched_ext during task placement.

The policy keeps hints short-lived, uses explicit workload opt-in, rejects overloaded targets, and selects a low-load CPU in the same NUMA node before using the scheduler default.
