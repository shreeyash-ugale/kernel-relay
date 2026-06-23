#!/usr/bin/env bash
set -euo pipefail
systemctl disable --now kernel-relay.service 2>/dev/null || true
rm -f /etc/systemd/system/kernel-relay.service /usr/local/bin/kernel-relay
rm -rf /usr/local/lib/kernel-relay
systemctl daemon-reload
