#!/usr/bin/env bash
# Show where NIC queue interrupts are placed.
set -euo pipefail

echo 'nic_queue_irqs:'
grep -E 'comp|TxRx|Tx-Rx|input|output' /proc/interrupts 2>/dev/null | while read -r line; do
  irq="${line%%:*}"
  irq="${irq// /}"
  printf '  irq %s -> cpus %s  %s\n' "$irq" "$(cat "/proc/irq/$irq/smp_affinity_list" 2>/dev/null)" "${line##* }"
done
