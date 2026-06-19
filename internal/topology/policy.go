package topology

type PlacementReason string

const (
	Hint            PlacementReason = "hint"
	NUMAFallback    PlacementReason = "numa_fallback"
	DefaultFallback PlacementReason = "default_fallback"
)

type CPU struct {
	ID          int
	NUMANode    int
	Utilization int
	Online      bool
}

type CPUSelection struct {
	CPU    int
	Reason PlacementReason
}

// Select preserves locality when the hint is usable and falls back to the
// least-loaded CPU in the same NUMA node before using the scheduler default.
func SelectCPU(hintedCPU int, cpus []CPU, threshold, defaultCPU int) CPUSelection {
	var hinted *CPU
	for i := range cpus {
		if cpus[i].ID == hintedCPU {
			hinted = &cpus[i]
			break
		}
	}
	if hinted == nil {
		return CPUSelection{CPU: defaultCPU, Reason: DefaultFallback}
	}
	if hinted.Utilization < threshold {
		return CPUSelection{CPU: hinted.ID, Reason: Hint}
	}
	var best *CPU
	for i := range cpus {
		cpu := &cpus[i]
		if cpu.NUMANode != hinted.NUMANode || cpu.Utilization >= threshold {
			continue
		}
		if best == nil || cpu.Utilization < best.Utilization || (cpu.Utilization == best.Utilization && cpu.ID < best.ID) {
			best = cpu
		}
	}
	if best != nil {
		return CPUSelection{CPU: best.ID, Reason: NUMAFallback}
	}
	return CPUSelection{CPU: defaultCPU, Reason: DefaultFallback}
}
