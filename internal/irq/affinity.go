// Package irq reads interrupt CPU affinity. Writes arrive with the appliers.
package irq

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/shreeyash-ugale/kernel-relay/internal/cpulist"
)

// Snapshot maps IRQ -> CPUs, taken before the agent first changes anything.
type Snapshot map[int][]int

// GetAffinity reads <root>/proc/irq/<irq>/smp_affinity_list.
func GetAffinity(root string, irq int) ([]int, error) {
	raw, err := os.ReadFile(affinityPath(root, irq))
	if err != nil {
		return nil, fmt.Errorf("read IRQ %d affinity: %w", irq, err)
	}
	cpus, err := cpulist.Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("IRQ %d affinity: %w", irq, err)
	}
	return cpus, nil
}

// Save reads the affinity of every IRQ in irqs.
func Save(root string, irqs []int) (Snapshot, error) {
	snap := make(Snapshot, len(irqs))
	for _, irq := range irqs {
		cpus, err := GetAffinity(root, irq)
		if err != nil {
			return nil, err
		}
		snap[irq] = cpus
	}
	return snap, nil
}

func affinityPath(root string, irq int) string {
	return filepath.Join(root, "proc/irq", itoa(irq), "smp_affinity_list")
}

func itoa(n int) string { return strconv.Itoa(n) }
