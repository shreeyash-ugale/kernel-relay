# Getting started

Install a signed Linux amd64 release on a Kubernetes node with containerd,
cgroup v2 and BTF.

```bash
tar -xzf kernel-relay_0.1.0_linux_amd64.tar.gz
cd kernel-relay_0.1.0_linux_amd64
sudo ./install.sh
sudoedit /etc/kernel-relay/config.yaml
sudo kernel-relay check
sudo kernel-relay plan --for 60s
```

Run `plan` while the node carries realistic traffic. It prints the IRQ CPUs and
queue placement the sizer recommends and applies nothing.

Add `kernel-relay.io/enabled: "true"` to a Ready Pod on the local node to have
the daemon track it.
