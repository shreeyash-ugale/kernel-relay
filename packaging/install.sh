#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
install -Dm0755 "$root/bin/kernel-relay" /usr/local/bin/kernel-relay
install -Dm0755 "$root/bin/kernel_relay_loader" /usr/local/lib/kernel-relay/kernel_relay_loader
install -Dm0644 "$root/build/xdp_informant.bpf.o" /usr/local/lib/kernel-relay/xdp_informant.bpf.o
install -Dm0644 "$root/build/kernel_relay_consumer.bpf.o" /usr/local/lib/kernel-relay/kernel_relay_consumer.bpf.o
install -Dm0644 "$root/config/kernel-relay.yaml" /etc/kernel-relay/config.yaml
install -Dm0644 "$root/packaging/systemd/kernel-relay.service" /etc/systemd/system/kernel-relay.service
install -d -m0750 /var/lib/kernel-relay/reports
systemctl daemon-reload
