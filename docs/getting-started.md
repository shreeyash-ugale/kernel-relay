# Getting started

Install a signed Linux amd64 release on a Kubernetes node with containerd, cgroup v2, BTF, sched_ext, and generic XDP support.

```bash
tar -xzf kernel-relay_0.1.0_linux_amd64.tar.gz
cd kernel-relay_0.1.0_linux_amd64
sudo ./install.sh
sudoedit /etc/kernel-relay/config.yaml
sudo systemctl enable --now kernel-relay
sudo kernel-relay check
```

Add `kernel-relay.io/enabled: "true"` to a Ready Pod scheduled on the local node. The service reconciles that Pod's IP address and leaf cgroup identity.
