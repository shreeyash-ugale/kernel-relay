#!/usr/bin/env bash
set -euo pipefail

if [[ "$(id -u)" -ne 0 ]]; then
  echo "run as root" >&2
  exit 1
fi
curl -sfL https://get.k3s.io | sh -
until kubectl get nodes >/dev/null 2>&1; do sleep 2; done
kubectl apply -f deploy/namespace.yaml
