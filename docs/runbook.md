# SCX-Direct runbook

1. Run `sudo ./scripts/remote-check.sh` on TG and record the output.
2. Run `sudo ./scripts/install-k3s.sh` if k3s is absent.
3. Build BPF objects with `./scripts/build-bpf.sh` and build the loader with `make -C loader`.
4. Start the scheduler loader and verify `/sys/kernel/sched_ext/state` and its ops name.
5. Discover the fixture Pod's host-side veth, attach generic XDP, then generate ingress HTTP traffic.
6. Run baseline and enabled experiments with identical traffic and store reports under `reports/`.
7. Stop the scheduler, detach XDP, delete the fixture Pod, and verify the scheduler state returns to normal.

The default cleanup never uninstalls k3s. Use the documented k3s uninstall command only when the VM should be returned to its pre-test state.
