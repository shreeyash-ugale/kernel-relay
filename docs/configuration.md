# Configuration

Kernel Relay reads `/etc/kernel-relay/config.yaml` by default
([example](../config/kernel-relay.yaml)).

| Field | Default | Purpose |
| --- | --- | --- |
| `nodeName` | required | Kubernetes node managed by this instance. |
| `kubeconfig` | `/etc/kubernetes/kubelet.conf` | Kubernetes client configuration (k3s: `/etc/rancher/k3s/k3s.yaml`). |
| `mode` | `cpuset` | `cpuset`: IRQ affinity plus cgroup cpusets. `sched` is reserved. |
| `nics[].name` | required | NIC whose queue IRQs are managed. |
| `nics[].queuePattern` | built in | Regular expression over IRQ handler names, for drivers the default misses. |
| `nics[].irqs` | discovered | Explicit queue IRQ list, replacing discovery. |
| `sizer.targetUtil` | `0.85` | Wanted average network load per IRQ CPU. |
| `sizer.growAbove`, `sizer.growAfter` | `0.90`, `2s` | Add a CPU when any IRQ CPU stays above this load for this long. |
| `sizer.shrinkMargin`, `sizer.shrinkAfter` | `0.15`, `30s` | Remove a CPU when one fewer would still sit below `targetUtil - margin` for this long. |
| `sizer.minDwell` | `10s` | Minimum time between changes. |
| `sizer.moveImbalance` | `0.20` | Move a queue only when CPU loads differ by more than this. |
| `sizer.minNet`, `sizer.maxNet` | `1`, `0` | Bounds on IRQ CPUs; `0` means the number of queues. |
| `others.policy` | `share` | `share`: other Pods may use IRQ CPUs. `confine`: keep them on the IRQ CPUs plus `sharedCPUs`. |
| `meter` | `auto` | `auto`, `bpf` or `proc`. |
| `meterIRQCost` | `0s` | CPU time each NIC interrupt costs outside its handler. `0s` on bare metal; fit it in a VM with `kernel-relay-probe` (FIT line). |
| `tick` | `1s` | Metering and decision interval. |
| `mapRoot` | `/sys/fs/bpf/kernel-relay` | Pinned BPF map directory. |
| `assetDir` | `/usr/local/lib/kernel-relay` | Where `meter.bpf.o` is installed. |
| `stateDir` | `/var/lib/kernel-relay` | State saved for restore. |
| `metricsAddress` | `127.0.0.1:9464` | Local Prometheus listener. |
