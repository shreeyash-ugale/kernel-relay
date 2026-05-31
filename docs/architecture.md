# SCX Direct architecture

SCX Direct is a Linux research prototype for evaluating whether a recent
network receive CPU can be used as a short-lived scheduling hint for a
Kubernetes workload. It does not pin tasks permanently and it does not claim
that a hint always improves latency or cache locality.

```mermaid
flowchart LR
  Client[Client Pod] -->|HTTP ingress| XDP[XDP informant on client host veth]
  XDP -->|destination IP to cgroup ID| IPMap[pod_ip_to_cgroup]
  XDP -->|CPU timestamp sequence| HintMap[cgroup_traffic_hints]
  Task[Fixture Pod task wakeup] --> SCX[sched_ext consumer]
  HintMap --> SCX
  SCX -->|select CPU or default fallback| Kernel[Linux scheduler dispatch]
  SCX --> Stats[scheduler stats and events]
```

## Components

| Component | Responsibility |
| --- | --- |
| Go CLI | Performs non-mutating preflight checks and exposes lifecycle commands: `check`, `install-cluster`, `deploy-fixture`, `run`, `status`, `benchmark`, `stop`, and `cleanup`. |
| Kubernetes adapter | Resolves Pod identity, IPv4 addresses, host-side veth peers, and cgroup-v2 IDs. The BPF mapping uses the leaf container cgroup inode, not the parent Pod slice. |
| XDP informant | Attaches in generic mode to the client Pod's host-side veth. For IPv4 traffic matching a managed destination address, it writes the current CPU, timestamp, and sequence to a bounded LRU hint map, then returns `XDP_PASS`. |
| sched_ext consumer | Reads the task's cgroup-v2 identity and accepts only a fresh hint (two-millisecond TTL). A valid hint dispatches to the selected local CPU; missing, stale, or invalid hints retain the default scheduler choice. |
| C loader | Reuses pinned maps, loads the sched_ext struct_ops program, keeps it registered until SIGINT or SIGTERM, and unregisters it on exit. |
| Benchmark runner | Captures paired default-scheduler and sched_ext samples, preserves raw perf output, emits CSV/JSON summaries, and removes XDP, pinned maps, and test Pods through an exit trap. |

## Safety boundaries

- Generic XDP is attached only after sched_ext is enabled. If scheduler setup fails, the exit trap detaches XDP and removes test state.
- The benchmark refuses a `MAP_DIR` outside `/sys/fs/bpf/scx-direct` to prevent an accidental broad deletion.
- The runner discovers the client host veth dynamically from the container network namespace. Do not hard-code veth names.
- Reports distinguish unsupported perf events from zero counts. Event names are part of the experiment configuration.
- Cleanup restores the normal scheduler. Verify it with `sudo ./bin/xdp-sched status`.

## Operational flow

1. Run preflight and build the BPF objects and loader.
2. Deploy the fixture and client Pods, resolve the leaf fixture cgroup and client veth.
3. Measure the baseline with the default scheduler and identical request traffic.
4. Pin shared maps, register sched_ext, confirm it is enabled, then attach XDP.
5. Measure the enabled run and save raw perf data, BPF hint data, stats, CSV, and JSON.
6. Detach XDP, unregister sched_ext, remove pinned maps and test Pods, then audit the clean state.
