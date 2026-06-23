#!/usr/bin/env bash
set -euo pipefail
version="${VERSION:-0.1.0}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="$root/dist/kernel-relay_${version}_linux_amd64"
rm -rf "$out"
mkdir -p "$out/bin" "$out/build" "$out/config" "$out/packaging/systemd" "$out/scripts"
cp "$root/scripts/cleanup.sh" "$root/scripts/status.sh" "$out/scripts/"
cp "$root/bin/kernel-relay" "$out/bin/"
shopt -s nullglob
objects=("$root/build/"*.bpf.o)
if ((${#objects[@]})); then cp "${objects[@]}" "$out/build/"; fi
cp "$root/config/kernel-relay.yaml" "$out/config/"
cp "$root/packaging/install.sh" "$root/packaging/uninstall.sh" "$out/"
cp "$root/packaging/systemd/kernel-relay.service" "$out/packaging/systemd/"
cp "$root/LICENSE" "$root/README.md" "$out/"
tar -C "$root/dist" -czf "$root/dist/kernel-relay_${version}_linux_amd64.tar.gz" "$(basename "$out")"
sha256sum "$root/dist/kernel-relay_${version}_linux_amd64.tar.gz" > "$root/dist/checksums.txt"
