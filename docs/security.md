# Security

Kernel Relay runs with host-level BPF, network and cgroup access. Install it
only on nodes controlled by trusted operators. The systemd unit uses a local
metrics listener and starts only after a preflight check.

Use explicit workload annotations, protect the Kubernetes credentials the agent
reads, and report vulnerabilities through the repository security advisory
workflow.
