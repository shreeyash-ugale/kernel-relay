#!/usr/bin/env bash
set -euo pipefail
systemctl disable --now scx-direct.service 2>/dev/null || true
rm -f /etc/systemd/system/scx-direct.service /usr/local/bin/scx-direct
rm -rf /usr/local/lib/scx-direct
systemctl daemon-reload
