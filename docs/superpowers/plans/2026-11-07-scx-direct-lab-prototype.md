# SCX-Direct Lab Prototype Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a reproducible Linux prototype that correlates Kubernetes Pod ingress traffic with a pod-facing XDP CPU hint and consumes that hint from a sched_ext scheduler, with observable fallbacks and benchmark output.

**Architecture:** A C/libbpf-compatible loader owns the kernel-critical XDP and sched_ext programs. A Go CLI owns preflight checks, k3s/workload orchestration, Pod/veth/cgroup discovery, pinned-map reconciliation, telemetry, and experiments. The initial capture point is generic XDP on the test Pod's host-side veth.

**Tech Stack:** C, libbpf, clang/LLVM, BPF CO-RE, sched_ext, Go, Kubernetes client-go, k3s, bpftool, perf/tracefs.

**Spec:** `SCX-Direct.md` plus the approved design in the conversation.

## Global Constraints

- Linux target only; Windows is used for source control and orchestration.
- k3s single-node cluster is required for acceptance.
- Kernel/toolchain prerequisites may be installed on TG and TG may be rebooted when required.
- Generic XDP attaches to the test Pod's host-side veth; traffic scope is ingress only.
- Hints are best-effort latest-writer values with sequence numbers; stale threshold is 2 ms.
- Scheduler placement is measured as a hint/dispatch decision, never described as permanent CPU affinity.
- Scheduler must be verified before XDP attach; failure detaches XDP and leaves workloads under the normal scheduler.
- Commits are logical, multiple, attributed only to the user's configured Git identity, and backdated chronologically within May 2026.

## Review Focus

- Unsupported kernel or missing BTF/sched_ext: preflight must stop before attachment and explain the missing feature.
- k3s/containerd cgroup layout drift: resolver must fail diagnostically rather than map the wrong Pod.
- Dynamic Pod veth discovery: attach must target the actual host-side veth and clean it up.
- Hint overwrite/staleness: counters and sequence numbers must expose best-effort behavior.
- Scheduler exit/registration failure: XDP must not remain attached without the scheduler contract.

### Task 1: Repository, Go module, and preflight contracts

**Files:**
- Create: `go.mod`, `cmd/xdp-sched/main.go`, `internal/config/config.go`, `internal/preflight/check.go`, `internal/preflight/check_test.go`, `Makefile`, `.gitignore`, `README.md`.

**Interfaces:**
- `Check(ctx context.Context, cfg Config) Report` reports kernel, BTF, cgroup, toolchain, interface, privilege, and k3s readiness.
- CLI subcommands: `check`, `install-cluster`, `deploy-fixture`, `run`, `status`, `benchmark`, `stop`, `cleanup`.

- [ ] Add failing tests for missing command, incompatible kernel, and valid report formatting.
- [ ] Implement typed config and preflight checks without mutating the host.
- [ ] Add CLI help and Make targets for `test`, `build`, `bpf`, `install`, and `clean`.
- [ ] Run `go test ./...`; commit as `chore: bootstrap scx-direct tooling`.

### Task 2: Shared BPF ABI and XDP informant

**Files:**
- Create: `bpf/scx_direct.h`, `bpf/xdp_informant.bpf.c`, `internal/bpf/maps.go`, `internal/bpf/maps_test.go`, `scripts/build-bpf.sh`.

**Interfaces:**
- `struct traffic_hint { __u32 cpu; __u32 pad; __u64 timestamp_ns; __u64 sequence; }`.
- Maps: `pod_ip_to_cgroup`, `cgroup_traffic_hints`, `scheduler_stats`, `events`.
- XDP program parses bounded Ethernet/IPv4 ingress, updates the cgroup hint, and returns `XDP_PASS`.

- [ ] Test Go decoding and ABI sizes against the C constants.
- [ ] Implement verifier-safe parsing, map definitions, counters, and CO-RE build script.
- [ ] Add fixture-map mode for local unit/integration tests.
- [ ] Build with clang/bpftool on Linux; commit as `feat: add xdp traffic informant`.

### Task 3: sched_ext consumer and loader

**Files:**
- Create: `bpf/scx_consumer.bpf.c`, `loader/scx_direct_loader.c`, `loader/Makefile`, `internal/bpf/scheduler.go`, `internal/bpf/scheduler_test.go`.

**Interfaces:**
- `scheduler_start --map-dir /sys/fs/bpf/scx-direct --ttl-ns 2000000`.
- `scheduler_stop` unregisters struct_ops and restores normal scheduling.
- Stats reasons: `hit`, `missing`, `stale`, `invalid_cpu`, `overloaded`, `numa_fallback`, `default_fallback`.

- [ ] Add tests for stale, disallowed, and fallback decision accounting.
- [ ] Implement CO-RE task/cgroup lookup using the target kernel's supported mechanism.
- [ ] Implement safe default DSQ behavior and direct local dispatch when valid.
- [ ] Load/unload with libbpf and expose state/ops verification.
- [ ] Run Linux verifier/load tests; commit as `feat: add sched-ext handoff consumer`.

### Task 4: Kubernetes and host-network adapters

**Files:**
- Create: `internal/k8s/client.go`, `internal/k8s/reconcile.go`, `internal/k8s/cgroup.go`, `internal/k8s/veth.go`, tests for each, `deploy/namespace.yaml`, `deploy/fixture.yaml`.

**Interfaces:**
- `Reconciler.SyncPod(ctx context.Context, pod *corev1.Pod) error`.
- `ResolveCgroupID(ctx context.Context, podUID types.UID) (uint64, error)`.
- `FindHostVeth(ctx context.Context, podIP net.IP) (string, error)`.
- Fixture is an ingress HTTP server that blocks on socket input and performs configurable CPU work.

- [ ] Test UID normalization, IPv4 mapping, cgroup path matching, and veth parser fixtures.
- [ ] Implement informer-based add/update/delete reconciliation and pinned-map updates.
- [ ] Implement k3s/containerd cgroup-v2 discovery with diagnostic errors.
- [ ] Implement Pod netns/host-veth discovery and generic-XDP attach target validation.
- [ ] Commit as `feat: integrate kubernetes pod discovery`.

### Task 5: Experiment orchestration and safety lifecycle

**Files:**
- Create: `internal/run/lifecycle.go`, `internal/run/benchmark.go`, tests, `scripts/install-k3s.sh`, `scripts/remote-check.sh`, `scripts/run-experiment.sh`, `scripts/cleanup.sh`, `docs/runbook.md`.

**Interfaces:**
- Lifecycle order: preflight → maps → scheduler verify → Pod deploy → veth discovery → XDP attach → traffic → telemetry → detach/stop.
- `RunExperiment(ctx context.Context, cfg ExperimentConfig) (Report, error)`.
- Baseline is default CFS/EEVDF with identical workload and ingress traffic; enabled runs are interleaved.

- [ ] Test fail-closed lifecycle when scheduler load fails and cleanup idempotency.
- [ ] Implement k3s install/check, fixture deployment, traffic generation, and cleanup with explicit uninstall option.
- [ ] Collect p50/p99/p99.9, CPU migrations, selected/actual CPU events, hint counters, and available cache counters.
- [ ] Add reproducible report JSON/CSV and human-readable summary.
- [ ] Commit as `feat: add end-to-end experiment runner`.

### Task 6: Linux integration, verification, and repository publication

**Files:**
- Modify: `README.md`, `docs/runbook.md`, `Makefile`.
- Create: `docs/benchmark-template.md`, `docs/target-environment.md`.

- [ ] Run the full preflight and build on TG after SSH access is restored.
- [ ] Install compatible kernel/toolchain/k3s as needed, reboot only through the scripted guarded path, and rerun preflight.
- [ ] Execute baseline and scheduler-enabled experiments and preserve reports.
- [ ] Verify scheduler unload, XDP detach, map cleanup, and closed SSH processes/connections.
- [ ] Run `go test ./...`, Linux build/verifier checks, and the documented integration command.
- [ ] Commit as `docs: document scx-direct validation`; create the GitHub repository with `gh`, push all commits, and verify remote history.

## Commit Policy

Use the configured identity only: `Shreeyash Ugale <shreeyash.santosh2023@vitstudent.ac.in>`. Set both `GIT_AUTHOR_DATE` and `GIT_COMMITTER_DATE` explicitly to chronological dates in May 2026 for each commit. Do not mention any assistant, agent, or tool name in commit messages, authorship, trailers, or repository files.
