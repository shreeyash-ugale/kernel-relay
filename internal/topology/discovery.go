package topology

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const MaxCPUs = 256

// CPU is one logical CPU.
type CPU struct {
	ID       int
	NUMANode int
	Online   bool
}

// DiscoverCPUTopology reads CPU and NUMA topology from sysfs.
func DiscoverCPUTopology(sysfsRoot string) ([]CPU, error) {
	entries, err := os.ReadDir(filepath.Join(sysfsRoot, "cpu"))
	if err != nil {
		return nil, fmt.Errorf("read CPU topology: %w", err)
	}
	cpus := make([]CPU, 0)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "cpu") {
			continue
		}
		id, err := strconv.Atoi(strings.TrimPrefix(entry.Name(), "cpu"))
		if err != nil {
			continue
		}
		node := 0
		children, _ := os.ReadDir(filepath.Join(sysfsRoot, "cpu", entry.Name()))
		for _, child := range children {
			if strings.HasPrefix(child.Name(), "node") {
				if parsed, err := strconv.Atoi(strings.TrimPrefix(child.Name(), "node")); err == nil {
					node = parsed
				}
			}
		}
		// cpuN/online is absent for CPUs that cannot be offlined (often cpu0).
		online := true
		if raw, err := os.ReadFile(filepath.Join(sysfsRoot, "cpu", entry.Name(), "online")); err == nil {
			online = strings.TrimSpace(string(raw)) == "1"
		}
		cpus = append(cpus, CPU{ID: id, NUMANode: node, Online: online})
	}
	sort.Slice(cpus, func(i, j int) bool { return cpus[i].ID < cpus[j].ID })
	if len(cpus) == 0 {
		return nil, fmt.Errorf("no online CPUs discovered")
	}
	if len(cpus) > MaxCPUs {
		return nil, fmt.Errorf("%d online CPUs exceeds supported maximum %d", len(cpus), MaxCPUs)
	}
	return cpus, nil
}

// NICNUMANode reads <root>/sys/class/net/<dev>/device/numa_node. A value of -1
// (no NUMA information) becomes 0.
func NICNUMANode(root, dev string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(root, "sys/class/net", dev, "device/numa_node"))
	if err != nil {
		return 0, fmt.Errorf("read %s NUMA node: %w", dev, err)
	}
	node, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, fmt.Errorf("parse %s NUMA node: %w", dev, err)
	}
	if node < 0 {
		node = 0
	}
	return node, nil
}
