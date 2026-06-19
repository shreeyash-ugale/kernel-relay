#!/usr/bin/env bash
set -euo pipefail

# Stop any loader, wherever it was installed.
pkill -TERM -f 'kernel_relay_loader' 2>/dev/null || true

# Detach the informant from every interface and mode it is attached to. This
# also covers a daemon that crashed before running its own teardown.
detach_informant() {
  local entry dev mode id name
  command -v jq >/dev/null || return 0
  while read -r entry; do
    dev="$(jq -r .devname <<<"$entry")"
    mode="$(jq -r '.mode // empty' <<<"$entry")"
    id="$(jq -r '.id // empty' <<<"$entry")"
    [[ -n "$id" ]] || continue
    name="$(bpftool -j prog show id "$id" 2>/dev/null | jq -r .name)"
    [[ "$name" == xdp_informant ]] || continue
    case "$mode" in
      driver) bpftool net detach xdpdrv dev "$dev" || true ;;
      generic) bpftool net detach xdpgeneric dev "$dev" || true ;;
      offload) bpftool net detach xdpoffload dev "$dev" || true ;;
    esac
  done < <(bpftool -j net show 2>/dev/null | jq -c '.[0].xdp[]?')
}
detach_informant
if [[ -n "${KERNEL_RELAY_XDP_DEV:-}" ]]; then
  bpftool net detach xdpgeneric dev "$KERNEL_RELAY_XDP_DEV" 2>/dev/null || true
  bpftool net detach xdpdrv dev "$KERNEL_RELAY_XDP_DEV" 2>/dev/null || true
fi
rm -rf /sys/fs/bpf/kernel-relay 2>/dev/null || true
kubectl -n kernel-relay delete pod kernel-relay-client --ignore-not-found=true 2>/dev/null || true
kubectl -n kernel-relay delete pod kernel-relay-fixture --ignore-not-found=true 2>/dev/null || true
