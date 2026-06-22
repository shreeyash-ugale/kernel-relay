# Observability

Prometheus text metrics are served on `127.0.0.1:9464/metrics`.

| Metric | Meaning |
| --- | --- |
| `kernel_relay_managed_pods` | Opted-in Pods currently tracked. |
| `kernel_relay_failures_total{operation}` | Failures by operation. |

`kernel-relay plan` prints per-tick network load on the IRQ CPUs and each
change the sizer would make.
