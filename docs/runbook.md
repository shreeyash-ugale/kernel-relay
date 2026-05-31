# SCX-Direct runbook

1. Run `sudo ./scripts/remote-check.sh` on TG and record the output.
2. Run `sudo ./scripts/install-k3s.sh` if k3s is absent.
3. Build BPF objects with `./scripts/build-bpf.sh` and build the loader with `make -C loader`.
4. Start the scheduler loader and verify `/sys/kernel/sched_ext/state` and its ops name.
5. Attach generic XDP to the source client Pod's host-side veth. XDP is receive-only, so this is the ingress point for client-to-fixture traffic; a destination Pod's host veth observes the reverse direction.
6. Run baseline and enabled experiments with identical traffic and store reports under `reports/`.
7. Stop the scheduler, detach XDP, delete the fixture Pod, and verify the scheduler state returns to normal.

The workload identity is the leaf container cgroup-v2 inode (`/proc/<server-pid>/cgroup`), not the parent Pod slice inode. The default cleanup never uninstalls k3s. Use the documented k3s uninstall command only when the VM should be returned to its pre-test state.
