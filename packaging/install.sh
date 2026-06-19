#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
lib=/usr/local/lib/kernel-relay
install -Dm0755 "$root/bin/kernel-relay" /usr/local/bin/kernel-relay
install -Dm0755 "$root/bin/kernel_relay_loader" "$lib/kernel_relay_loader"
for object in xdp_informant acceptor kernel_relay_consumer; do
  install -Dm0644 "$root/build/$object.bpf.o" "$lib/$object.bpf.o"
done
for script in cleanup.sh status.sh run-benchmark.sh run-experiment.sh; do
  install -Dm0755 "$root/scripts/$script" "$lib/scripts/$script"
done
if [[ ! -e /etc/kernel-relay/config.yaml ]]; then
  install -Dm0644 "$root/config/kernel-relay.yaml" /etc/kernel-relay/config.yaml
fi
install -Dm0644 "$root/packaging/systemd/kernel-relay.service" /etc/systemd/system/kernel-relay.service
install -d -m0750 /var/lib/kernel-relay/reports
systemctl daemon-reload
