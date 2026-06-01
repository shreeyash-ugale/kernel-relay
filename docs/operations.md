# Operations

```bash
sudo systemctl status scx-direct
sudo scx-direct status
sudo systemctl restart scx-direct
sudo systemctl stop scx-direct
```

Annotate managed workloads with `scx-direct.io/enabled: "true"`. The service manages Ready local-node Pods carrying that annotation. Removing the annotation, deleting the Pod, or changing its IP removes its BPF map entry.
