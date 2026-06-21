package meter

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// userHZ is the unit of /proc/stat times. Linux fixes it at 100 for user space.
const userHZ = 100

// ProcMeter reads the irq and softirq columns of /proc/stat. It is only right
// on kernels with IRQ time accounting, and it counts every softirq, not only
// network ones.
type ProcMeter struct {
	path string
}

func NewProc(root string) (*ProcMeter, error) {
	m := &ProcMeter{path: filepath.Join(root, "proc/stat")}
	if _, err := m.Read(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *ProcMeter) Read() (Sample, error) {
	file, err := os.Open(m.path)
	if err != nil {
		return Sample{}, fmt.Errorf("read /proc/stat: %w", err)
	}
	defer file.Close()
	sample := Sample{At: time.Now()}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 8 || !strings.HasPrefix(fields[0], "cpu") || fields[0] == "cpu" {
			continue
		}
		cpu, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
		if err != nil {
			continue
		}
		irq, _ := strconv.ParseUint(fields[6], 10, 64)
		softirq, _ := strconv.ParseUint(fields[7], 10, 64)
		for len(sample.NetNS) <= cpu {
			sample.NetNS = append(sample.NetNS, 0)
		}
		sample.NetNS[cpu] = (irq + softirq) * uint64(time.Second/userHZ)
	}
	if err := scanner.Err(); err != nil {
		return Sample{}, err
	}
	if len(sample.NetNS) == 0 {
		return Sample{}, fmt.Errorf("no per-CPU lines in %s", m.path)
	}
	return sample, nil
}

func (m *ProcMeter) Close() error { return nil }
