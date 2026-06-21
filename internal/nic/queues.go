// Package nic finds a NIC's queue interrupts and counts them.
package nic

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

// DefaultQueuePattern matches queue IRQ handler names of common drivers
// (mlx5 comp, i40e/ice/ixgbe TxRx, virtio input/output, ena Tx-Rx).
var DefaultQueuePattern = regexp.MustCompile(`comp|TxRx|Tx-Rx|input|output|rx|tx`)

// QueueIRQs returns the queue IRQs of every NIC in nics, sorted. A NIC's
// explicit IRQ list replaces discovery; its queuePattern replaces the default.
func QueueIRQs(root string, nics []config.NICConfig) ([]int, error) {
	var irqs []int
	for _, n := range nics {
		if len(n.IRQs) > 0 {
			irqs = append(irqs, n.IRQs...)
			continue
		}
		pattern := DefaultQueuePattern
		if n.QueuePattern != "" {
			var err error
			if pattern, err = regexp.Compile(n.QueuePattern); err != nil {
				return nil, fmt.Errorf("nic %s queuePattern: %w", n.Name, err)
			}
		}
		found, err := DiscoverQueues(root, n.Name, pattern)
		if err != nil {
			return nil, err
		}
		irqs = append(irqs, found...)
	}
	slices.Sort(irqs)
	return irqs, nil
}

// DiscoverQueues returns, sorted, dev's MSI IRQs whose handler name
// (/sys/kernel/irq/<n>/actions) matches pattern. Non-queue IRQs, such as the
// mlx5 control IRQ, are left out.
func DiscoverQueues(root, dev string, pattern *regexp.Regexp) ([]int, error) {
	entries, err := os.ReadDir(filepath.Join(root, "sys/class/net", dev, "device/msi_irqs"))
	if err != nil {
		return nil, fmt.Errorf("list %s MSI IRQs: %w", dev, err)
	}
	var irqs []int
	for _, e := range entries {
		irq, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		action, err := os.ReadFile(irqFile(root, irq, "actions"))
		if err == nil && pattern.Match(action) {
			irqs = append(irqs, irq)
		}
	}
	if len(irqs) == 0 {
		return nil, fmt.Errorf("%s has no queue IRQ matching %q", dev, pattern)
	}
	slices.Sort(irqs)
	return irqs, nil
}

// ReadIRQCounts returns each IRQ's cumulative interrupt count per CPU.
func ReadIRQCounts(root string, irqs []int) (map[int][]uint64, error) {
	counts := make(map[int][]uint64, len(irqs))
	for _, irq := range irqs {
		raw, err := os.ReadFile(irqFile(root, irq, "per_cpu_count"))
		if err != nil {
			return nil, fmt.Errorf("read IRQ %d counts: %w", irq, err)
		}
		fields := strings.Split(strings.TrimSpace(string(raw)), ",")
		perCPU := make([]uint64, len(fields))
		for cpu, f := range fields {
			if perCPU[cpu], err = strconv.ParseUint(f, 10, 64); err != nil {
				return nil, fmt.Errorf("parse IRQ %d counts: %w", irq, err)
			}
		}
		counts[irq] = perCPU
	}
	return counts, nil
}

func irqFile(root string, irq int, name string) string {
	return filepath.Join(root, "sys/kernel/irq", strconv.Itoa(irq), name)
}
