# Getting started

Install a signed Linux amd64 release on a Kubernetes node with containerd, cgroup v2, BTF, sched_ext, and generic XDP support.

```bash
tar -xzf scx-direct_0.1.0_linux_amd64.tar.gz
cd scx-direct_0.1.0_linux_amd64
sudo ./install.sh
sudoedit /etc/scx-direct/config.yaml
sudo systemctl enable --now scx-direct
sudo scx-direct check
```

Add `scx-direct.io/enabled: "true"` to a Ready Pod scheduled on the local node. The service reconciles that Pod's IP address and leaf cgroup identity.
