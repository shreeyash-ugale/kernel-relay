package topology

type Reason string

const (
	Hint            Reason = "hint"
	NUMAFallback    Reason = "numa_fallback"
	DefaultFallback Reason = "default_fallback"
)

type CPU struct {
	ID          int
	NUMANode    int
	Utilization int
}

type Selection struct {
	CPU    int
	Reason Reason
}

// Select preserves locality when the hint is usable and falls back to the
// least-loaded CPU in the same NUMA node before using the scheduler default.
func Select(hintedCPU int, cpus []CPU, threshold, defaultCPU int) Selection {
	var hinted *CPU
	for i := range cpus {
		if cpus[i].ID == hintedCPU {
			hinted = &cpus[i]
			break
		}
	}
	if hinted == nil {
		return Selection{CPU: defaultCPU, Reason: DefaultFallback}
	}
	if hinted.Utilization < threshold {
		return Selection{CPU: hinted.ID, Reason: Hint}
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
		return Selection{CPU: best.ID, Reason: NUMAFallback}
	}
	return Selection{CPU: defaultCPU, Reason: DefaultFallback}
}
