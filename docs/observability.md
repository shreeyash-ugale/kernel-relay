# Observability

SCX-Direct Kernel Relay exports Prometheus text metrics on `127.0.0.1:9464/metrics`.

| Metric | Meaning |
| --- | --- |
| `kernel_relay_scheduler_enabled` | sched_ext registration state. |
| `kernel_relay_managed_pods` | currently reconciled opt-in Pods. |
| `kernel_relay_hints_total{result}` | placement and fallback outcomes. |
| `kernel_relay_failures_total{operation}` | reconciliation, attachment, and cleanup failures. |
