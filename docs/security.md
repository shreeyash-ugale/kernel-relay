# Security

SCX-Direct Kernel Relay operates with host-level BPF, scheduler, network, and runtime access. Install it only on nodes controlled by trusted operators. The systemd unit limits writable paths to bpffs and the report directory, uses a local metrics listener, and starts only after a preflight check.

Use explicit workload annotations, protect the containerd socket, and report vulnerabilities through the repository security advisory workflow.
