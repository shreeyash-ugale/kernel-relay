#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
lib=/usr/local/lib/kernel-relay
install -Dm0755 "$root/bin/kernel-relay" /usr/local/bin/kernel-relay
shopt -s nullglob
for object in "$root"/build/*.bpf.o; do
  install -Dm0644 "$object" "$lib/$(basename "$object")"
done
for script in cleanup.sh status.sh; do
  install -Dm0755 "$root/scripts/$script" "$lib/scripts/$script"
done
if [[ ! -e /etc/kernel-relay/config.yaml ]]; then
  install -Dm0644 "$root/config/kernel-relay.yaml" /etc/kernel-relay/config.yaml
fi
install -Dm0644 "$root/packaging/systemd/kernel-relay.service" /etc/systemd/system/kernel-relay.service
install -d -m0750 /var/lib/kernel-relay
systemctl daemon-reload
