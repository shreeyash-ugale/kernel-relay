# Configuration

SCX Direct reads `/etc/scx-direct/config.yaml` by default.

| Field | Default | Purpose |
| --- | --- | --- |
| `nodeName` | required | Kubernetes node managed by this service instance. |
| `kubeconfig` | `/etc/kubernetes/kubelet.conf` | Host kubeconfig used for Pod watch and reconciliation. |
| `criEndpoint` | `unix:///run/containerd/containerd.sock` | containerd CRI endpoint. |
| `mapRoot` | `/sys/fs/bpf/scx-direct` | pinned BPF map root. |
| `metricsAddress` | `127.0.0.1:9464` | Prometheus listener. |
| `reportDir` | `/var/lib/scx-direct/reports` | benchmark artifact directory. |
| `hintTTL` | `2ms` | maximum accepted hint age. |
| `cpuUtilizationThreshold` | `80` | CPU load threshold for hint placement. |
