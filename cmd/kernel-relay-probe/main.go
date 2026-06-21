// kernel-relay-probe measures how busy CPUs are with a lowest-priority
// spinner, the ground truth for the network meter. On kernels without IRQ time
// accounting, /proc/stat misses interrupt time. A SCHED_IDLE spinner does not,
// because it only runs when nothing else, interrupts included, wants the CPU.
//
//	kernel-relay-probe calibrate --cpus 0-15 --for 5s --base FILE   # on an idle node
//	kernel-relay-probe measure --cpus 0-2 --for 10s --base FILE \
//	    [--meter build/meter.bpf.o --nic enp7s0] [--stats]
//
// measure prints, per CPU, the probe's busy fraction (1 - spin rate / idle
// rate). With --meter it also prints the BPF meter's network-busy fraction
// over the same window. --stats adds the meter hooks' cost from kernel BPF
// stats.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/shreeyash-ugale/kernel-relay/internal/cpulist"
	"github.com/shreeyash-ugale/kernel-relay/internal/meter"
	"github.com/shreeyash-ugale/kernel-relay/internal/nic"
)

const usage = "usage: kernel-relay-probe {calibrate|measure} --cpus LIST --for DURATION --base FILE [--meter OBJ --nic DEV [--irq-cost D]] [--stats]"

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "calibrate" && os.Args[1] != "measure") {
		fatal(errors.New(usage))
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	cpuFlag := flags.String("cpus", "", "CPUs to probe, e.g. 0-2")
	duration := flags.Duration("for", 10*time.Second, "measurement window")
	basePath := flags.String("base", "/tmp/kr-probe.base.json", "idle baseline file")
	meterObj := flags.String("meter", "", "meter.bpf.o: also run the BPF meter over the window")
	dev := flags.String("nic", "", "NIC whose queue IRQs the meter counts")
	stats := flags.Bool("stats", false, "print meter hook cost (enables kernel BPF stats)")
	irqCost := flags.Duration("irq-cost", 0, "meterIRQCost: CPU time the meter adds per NIC interrupt")
	_ = flags.Parse(os.Args[2:])
	var cpus []int
	if *cpuFlag != "none" || *meterObj == "" {
		var err error
		cpus, err = cpulist.Parse(*cpuFlag)
		if err != nil || len(cpus) == 0 {
			fatal(fmt.Errorf("--cpus: need a CPU list (or none with --meter), got %q", *cpuFlag))
		}
	}
	if os.Args[1] == "calibrate" {
		calibrate(cpus, *duration, *basePath)
		return
	}
	measure(cpus, *duration, *basePath, meterOptions{object: *meterObj, dev: *dev, stats: *stats, irqCost: *irqCost})
}

func calibrate(cpus []int, d time.Duration, basePath string) {
	rates, err := spin(cpus, d)
	if err != nil {
		fatal(err)
	}
	if err := saveBaseline(basePath, rates); err != nil {
		fatal(err)
	}
	for _, cpu := range cpus {
		fmt.Printf("cpu%d base=%.0f/s\n", cpu, rates[cpu])
	}
}

// meterOptions selects the BPF meter that runs beside the probe.
type meterOptions struct {
	object, dev string
	stats       bool
	irqCost     time.Duration
}

func measure(cpus []int, d time.Duration, basePath string, opts meterOptions) {
	base, err := loadBaseline(basePath)
	if err != nil {
		fatal(err)
	}
	var m *meter.BPFMeter
	if opts.object != "" {
		var stop func() error
		if m, stop, err = startMeter(opts); err != nil {
			fatal(err)
		}
		defer stop()
	}
	var before meter.Sample
	var statsBefore map[string]meter.ProgStat
	if m != nil {
		if before, err = m.Read(); err != nil {
			fatal(err)
		}
		statsBefore, _ = m.Stats()
	}
	rates := map[int]float64{}
	if len(cpus) == 0 {
		time.Sleep(d)
	} else if rates, err = spin(cpus, d); err != nil {
		fatal(err)
	}
	busy, err := probeBusy(base, rates)
	if err != nil {
		fatal(err)
	}
	var netBusy []float64
	var statsAfter map[string]meter.ProgStat
	var irqs []uint64
	if m != nil {
		after, err := m.Read()
		if err != nil {
			fatal(err)
		}
		statsAfter, _ = m.Stats()
		netBusy = meter.Busy(before, after)
		irqs = make([]uint64, len(after.IRQs))
		for cpu := range irqs {
			irqs[cpu] = after.IRQs[cpu] - before.IRQs[cpu]
		}
	}
	report(cpus, busy, netBusy)
	if len(cpus) > 0 && m != nil {
		extra := fitIRQCost(cpus, busy, netBusy, irqs, d)
		fmt.Printf("FIT meterIRQCost=%dns (current %dns, %+dns): the per-interrupt cost that makes the meter match the probe here\n",
			(opts.irqCost + extra).Nanoseconds(), opts.irqCost.Nanoseconds(), extra.Nanoseconds())
	}
	if opts.stats && statsBefore != nil && statsAfter != nil {
		reportStats(statsBefore, statsAfter, d)
	}
}

func startMeter(opts meterOptions) (*meter.BPFMeter, func() error, error) {
	if opts.dev == "" {
		return nil, nil, errors.New("--meter needs --nic")
	}
	irqs, err := nic.DiscoverQueues("/", opts.dev, nic.DefaultQueuePattern)
	if err != nil {
		return nil, nil, err
	}
	statsOff := func() error { return nil }
	if opts.stats {
		if statsOff, err = enableStats(); err != nil {
			return nil, nil, err
		}
	}
	m, err := meter.NewBPF(opts.object, irqs, opts.irqCost)
	if err != nil {
		_ = statsOff()
		return nil, nil, err
	}
	fmt.Printf("meter: %s queue IRQs %v, irq cost %s\n", opts.dev, irqs, opts.irqCost)
	return m, func() error { return errors.Join(m.Close(), statsOff()) }, nil
}

// probeBusy turns spin rates into busy fractions: 1 - rate/base, clamped to 0..1.
func probeBusy(base, rates map[int]float64) (map[int]float64, error) {
	busy := make(map[int]float64, len(rates))
	for cpu, rate := range rates {
		b, ok := base[cpu]
		if !ok || b <= 0 {
			return nil, fmt.Errorf("no idle baseline for CPU %d; run calibrate", cpu)
		}
		busy[cpu] = min(max(1-rate/b, 0), 1)
	}
	return busy, nil
}

func report(cpus []int, busy map[int]float64, netBusy []float64) {
	if len(cpus) == 0 { // --cpus none: meter only
		var total float64
		for cpu, b := range netBusy {
			total += b
			if b >= 0.005 {
				fmt.Printf("cpu%-3d meter_net=%5.1f%%\n", cpu, 100*b)
			}
		}
		fmt.Printf("meter total over all CPUs=%.2f CPUs\n", total)
		return
	}
	var sumProbe, sumMeter float64
	for _, cpu := range cpus {
		line := fmt.Sprintf("cpu%-3d probe_busy=%5.1f%%", cpu, 100*busy[cpu])
		sumProbe += busy[cpu]
		if netBusy != nil && cpu < len(netBusy) {
			line += fmt.Sprintf("  meter_net=%5.1f%%  diff=%+5.1f", 100*netBusy[cpu], 100*(netBusy[cpu]-busy[cpu]))
			sumMeter += netBusy[cpu]
		}
		fmt.Println(line)
	}
	n := float64(len(cpus))
	summary := fmt.Sprintf("AVG probe_busy=%.1f%%", 100*sumProbe/n)
	if netBusy != nil {
		var total float64
		for _, b := range netBusy {
			total += b
		}
		summary += fmt.Sprintf(" meter_net=%.1f%% diff=%+.1f points; meter total over all CPUs=%.2f CPUs",
			100*sumMeter/n, 100*(sumMeter-sumProbe)/n, total)
	}
	fmt.Println(summary)
}

func reportStats(before, after map[string]meter.ProgStat, window time.Duration) {
	names := make([]string, 0, len(after))
	for name := range after {
		names = append(names, name)
	}
	sort.Strings(names)
	var totalNS float64
	for _, name := range names {
		runs := after[name].RunCount - before[name].RunCount
		ns := float64(after[name].RunTime - before[name].RunTime)
		totalNS += ns
		avg := 0.0
		if runs > 0 {
			avg = ns / float64(runs)
		}
		fmt.Printf("STAT %-20s runs/s=%.0f avg_ns=%.1f\n", name, float64(runs)/window.Seconds(), avg)
	}
	fmt.Printf("STAT total hook time = %.3f%% of one CPU\n", 100*totalNS/float64(window.Nanoseconds()))
}

type baselineFile struct {
	Rates map[string]float64 `json:"ratesPerSecond"`
}

func saveBaseline(path string, rates map[int]float64) error {
	file := baselineFile{Rates: map[string]float64{}}
	for cpu, r := range rates {
		file.Rates[strconv.Itoa(cpu)] = r
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func loadBaseline(path string) (map[int]float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read baseline: %w", err)
	}
	var file baselineFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	rates := map[int]float64{}
	for key, r := range file.Rates {
		cpu, err := strconv.Atoi(key)
		if err != nil || cpu < 0 {
			return nil, fmt.Errorf("baseline %s: bad CPU %q", path, key)
		}
		rates[cpu] = r
	}
	return rates, nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "kernel-relay-probe:", err)
	os.Exit(1)
}

// fitIRQCost is the extra CPU time per NIC interrupt that would make the
// meter agree with the probe on cpus: the busy gap summed over cpus, divided
// by the interrupts those CPUs took. irqs is per CPU over the window.
func fitIRQCost(cpus []int, busy map[int]float64, netBusy []float64, irqs []uint64, window time.Duration) time.Duration {
	var gap float64
	var n uint64
	for _, cpu := range cpus {
		if cpu < len(netBusy) && cpu < len(irqs) {
			gap += busy[cpu] - netBusy[cpu]
			n += irqs[cpu]
		}
	}
	if n == 0 {
		return 0
	}
	return time.Duration(math.Round(gap * float64(window.Nanoseconds()) / float64(n)))
}
