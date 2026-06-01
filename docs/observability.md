# Observability

SCX Direct exports Prometheus text metrics on `127.0.0.1:9464/metrics`.

| Metric | Meaning |
| --- | --- |
| `scx_direct_scheduler_enabled` | sched_ext registration state. |
| `scx_direct_managed_pods` | currently reconciled opt-in Pods. |
| `scx_direct_hints_total{result}` | placement and fallback outcomes. |
| `scx_direct_failures_total{operation}` | reconciliation, attachment, and cleanup failures. |
