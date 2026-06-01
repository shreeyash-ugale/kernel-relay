#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
install -Dm0755 "$root/bin/scx-direct" /usr/local/bin/scx-direct
install -Dm0755 "$root/bin/scx_direct_loader" /usr/local/lib/scx-direct/scx_direct_loader
install -Dm0644 "$root/build/xdp_informant.bpf.o" /usr/local/lib/scx-direct/xdp_informant.bpf.o
install -Dm0644 "$root/build/scx_consumer.bpf.o" /usr/local/lib/scx-direct/scx_consumer.bpf.o
install -Dm0644 "$root/config/scx-direct.yaml" /etc/scx-direct/config.yaml
install -Dm0644 "$root/packaging/systemd/scx-direct.service" /etc/systemd/system/scx-direct.service
install -d -m0750 /var/lib/scx-direct/reports
systemctl daemon-reload
