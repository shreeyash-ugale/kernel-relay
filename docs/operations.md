# Operations

```bash
sudo systemctl status kernel-relay
sudo kernel-relay status
sudo kernel-relay plan --for 60s
sudo systemctl restart kernel-relay
sudo systemctl stop kernel-relay
```

The daemon tracks Ready local-node Pods that carry the annotation
`kernel-relay.io/enabled: "true"`. Removing the annotation or deleting the Pod
stops tracking it. `kernel-relay cleanup` removes the pinned BPF directory.
