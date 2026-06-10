# SCX-Direct Kernel Relay architecture

SCX-Direct Kernel Relay is a Linux node scheduling service that uses the recent network
receive CPU as a short-lived scheduling hint for the exact worker that
accepted an opt-in TCP connection. Hints use a two-millisecond TTL and guide
only that worker through sched_ext.

```mermaid
flowchart LR
  Client[Client Pod] -->|HTTP/TCP ingress| XDP[XDP informant]
  Accept[TCP accept hook] -->|flow to worker| FlowMap[flow_to_worker]
  XDP -->|IPv4/TCP tuple| FlowMap
  XDP -->|CPU timestamp sequence| HintMap[worker_hints]
  Task[Accepted worker wakeup] --> SCX[sched_ext consumer]
  HintMap --> SCX
  SCX -->|select CPU or default fallback| Kernel[Linux scheduler dispatch]
  SCX --> Stats[scheduler stats and events]
```

## Components

| Component | Responsibility |
| --- | --- |
| Go CLI | Performs non-mutating preflight checks and exposes lifecycle commands: `daemon`, `check`, `status`, `benchmark`, `cleanup`, and `version`. |
| Kubernetes adapter | Resolves Pod identity, IPv4 addresses, host-side veth peers, and cgroup-v2 IDs. The BPF mapping uses the leaf container cgroup inode, not the parent Pod slice. |
| TCP acceptor | Uses a CO-RE fexit hook on `inet_csk_accept` to map an IPv4/TCP flow to the accepting leaf-cgroup/TGID worker key. |
| XDP informant | Attaches in generic mode to an approved interface. For a mapped IPv4/TCP flow, it writes the receive CPU, timestamp, and sequence to that worker's bounded LRU hint map, then returns `XDP_PASS`. |
| sched_ext consumer | Reads the task's leaf-cgroup/TGID key and accepts only its fresh hint (two-millisecond TTL). It operates in partial-switch mode, so only explicitly opted-in workload processes enter `SCHED_EXT`; missing, stale, invalid, or cross-CPU hints retain the default scheduler choice. |
| C loader | Reuses pinned maps, loads the sched_ext struct_ops program, keeps it registered until SIGINT or SIGTERM, and unregisters it on exit. |
| Benchmark runner | Captures paired default-scheduler and sched_ext samples, preserves raw perf output, emits CSV/JSON summaries, and removes XDP, pinned maps, and test Pods through an exit trap. |

## Safety boundaries

- Generic XDP is attached only after sched_ext is enabled. If scheduler setup fails, the exit trap detaches XDP and removes test state.
- The benchmark refuses a `MAP_DIR` outside `/sys/fs/bpf/kernel-relay` to prevent an accidental broad deletion.
- The runner discovers the client host veth dynamically from the container network namespace. Do not hard-code veth names.
- Reports distinguish unsupported perf events from zero counts. Event names are part of the experiment configuration.
- Cleanup restores the normal scheduler. Verify it with `sudo kernel-relay status`.

## Operational flow

1. Run preflight and build the BPF objects and loader.
2. Deploy the fixture and client Pods, resolve the leaf fixture cgroup and client veth.
3. Measure the baseline with the default scheduler and identical request traffic.
4. Pin shared maps, register sched_ext, confirm it is enabled, then attach XDP.
5. Measure the enabled run and save raw perf data, BPF hint data, stats, CSV, and JSON.
6. Detach XDP, unregister sched_ext, remove pinned maps and test Pods, then audit the clean state.
