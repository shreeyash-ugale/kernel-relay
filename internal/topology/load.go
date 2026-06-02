package topology

import (
	"fmt"
	"strconv"
	"strings"
)

type CPUCounters struct{ Total, Idle uint64 }

func ParseCPUStat(raw string) (map[int]CPUCounters, error) {
	out := make(map[int]CPUCounters)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") || fields[0] == "cpu" {
			continue
		}
		cpu, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
		if err != nil {
			continue
		}
		values := make([]uint64, len(fields)-1)
		for i, field := range fields[1:] {
			values[i], err = strconv.ParseUint(field, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", fields[0], err)
			}
		}
		var total uint64
		for _, value := range values {
			total += value
		}
		idle := values[3]
		if len(values) > 4 {
			idle += values[4]
		}
		out[cpu] = CPUCounters{Total: total, Idle: idle}
	}
	return out, nil
}

func ComputeUtilization(previous, current map[int]CPUCounters) map[int]uint32 {
	out := make(map[int]uint32)
	for cpu, now := range current {
		before, ok := previous[cpu]
		if !ok || now.Total <= before.Total || now.Idle < before.Idle {
			continue
		}
		total := now.Total - before.Total
		busy := total - (now.Idle - before.Idle)
		out[cpu] = uint32(busy * 100 / total)
	}
	return out
}
