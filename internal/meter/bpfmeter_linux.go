package meter

import (
	"errors"
	"fmt"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
)

// meterCPU mirrors struct meter_cpu in bpf/kernel_relay.h.
type meterCPU struct {
	NetNS        uint64
	SoftirqStart uint64
	IRQStart     uint64
	InNetSoftirq uint64
	NICIRQs      uint64
}

var meterPrograms = []string{"meter_softirq_entry", "meter_softirq_exit", "meter_irq_entry", "meter_irq_exit"}

// BPFMeter runs bpf/meter.bpf.o. It needs root and kernel BTF.
type BPFMeter struct {
	coll    *ebpf.Collection
	values  *ebpf.Map
	links   []link.Link
	irqCost time.Duration
}

// NewBPF loads the meter object, marks nicIRQs as NIC queue IRQs and attaches
// the four tracepoint programs. Each NIC interrupt adds irqCost to its CPU's
// network time (0 on bare metal; see config meterIRQCost).
func NewBPF(objectPath string, nicIRQs []int, irqCost time.Duration) (*BPFMeter, error) {
	bits, err := irqBits(nicIRQs)
	if err != nil {
		return nil, err
	}
	spec, err := ebpf.LoadCollectionSpec(objectPath)
	if err != nil {
		return nil, fmt.Errorf("load meter object: %w", err)
	}
	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		return nil, fmt.Errorf("load meter programs: %w", err)
	}
	m := &BPFMeter{coll: coll, values: coll.Maps["meter_cpu"], irqCost: irqCost}
	for word, value := range bits {
		if value == 0 {
			continue
		}
		if err := coll.Maps["nic_irq_bits"].Put(uint32(word), value); err != nil {
			m.Close()
			return nil, fmt.Errorf("write NIC IRQ bitmap: %w", err)
		}
	}
	for _, name := range meterPrograms {
		l, err := link.AttachTracing(link.TracingOptions{Program: coll.Programs[name]})
		if err != nil {
			m.Close()
			return nil, fmt.Errorf("attach %s: %w", name, err)
		}
		m.links = append(m.links, l)
	}
	return m, nil
}

// Read returns the cumulative network time of every possible CPU.
func (m *BPFMeter) Read() (Sample, error) {
	var values []meterCPU
	if err := m.values.Lookup(uint32(0), &values); err != nil {
		return Sample{}, fmt.Errorf("read meter: %w", err)
	}
	sample := Sample{At: time.Now(), NetNS: make([]uint64, len(values)), IRQs: make([]uint64, len(values))}
	for cpu, v := range values {
		sample.NetNS[cpu] = withIRQCost(v.NetNS, v.NICIRQs, m.irqCost)
		sample.IRQs[cpu] = v.NICIRQs
	}
	return sample, nil
}

// ProgStat is one meter program's run count and total run time. Both stay 0
// unless kernel BPF stats are on (ebpf.EnableStats or
// /proc/sys/kernel/bpf_stats_enabled).
type ProgStat struct {
	RunCount uint64
	RunTime  time.Duration
}

// Stats returns each meter program's counters.
func (m *BPFMeter) Stats() (map[string]ProgStat, error) {
	stats := make(map[string]ProgStat, len(meterPrograms))
	for _, name := range meterPrograms {
		s, err := m.coll.Programs[name].Stats()
		if err != nil {
			return nil, fmt.Errorf("stats %s: %w", name, err)
		}
		stats[name] = ProgStat{RunCount: s.RunCount, RunTime: s.Runtime}
	}
	return stats, nil
}

// Close detaches the programs and frees the maps.
func (m *BPFMeter) Close() error {
	var errs []error
	for _, l := range m.links {
		errs = append(errs, l.Close())
	}
	m.links = nil
	m.coll.Close()
	return errors.Join(errs...)
}
