# Operations

```bash
sudo systemctl status kernel-relay
sudo kernel-relay status
sudo systemctl restart kernel-relay
sudo systemctl stop kernel-relay
```

Annotate managed workloads with `kernel-relay.io/enabled: "true"`. The service manages Ready local-node Pods carrying that annotation. Removing the annotation, deleting the Pod, or changing its IP removes its BPF map entry.
