package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/cpulist"
	"github.com/shreeyash-ugale/kernel-relay/internal/irq"
	"github.com/shreeyash-ugale/kernel-relay/internal/meter"
	"github.com/shreeyash-ugale/kernel-relay/internal/nic"
	"github.com/shreeyash-ugale/kernel-relay/internal/sizer"
	"github.com/shreeyash-ugale/kernel-relay/internal/topology"
)

// runPlan meters and decides for a while but applies nothing. It prints each
// decision and, with --trace, writes the per-tick load as CSV (the sizer's
// test data format).
func runPlan(args []string) {
	flags := flag.NewFlagSet("plan", flag.ExitOnError)
	configPath := flags.String("config", "/etc/kernel-relay/config.yaml", "daemon configuration path")
	duration := flags.Duration("for", 60*time.Second, "how long to meter")
	tracePath := flags.String("trace", "", "write per-tick load as CSV to this file")
	_ = flags.Parse(args)
	cfg := loadConfigFile(*configPath)

	irqs, err := nic.QueueIRQs("/", cfg.NICs)
	if err != nil {
		fatal(err)
	}
	candidates, err := candidateCPUs("/", cfg.NICs[0].Name)
	if err != nil {
		fatal(err)
	}
	m, source, err := openMeter(cfg, irqs)
	if err != nil {
		fatal(err)
	}
	defer m.Close()
	snap, err := irq.Save("/", irqs)
	if err != nil {
		fatal(err)
	}
	state := &sizer.State{QueueCPU: map[int]int{}}
	for q, cpus := range snap {
		if len(cpus) > 0 {
			state.QueueCPU[q] = cpus[0]
		}
	}
	trace := io.Discard
	if *tracePath != "" {
		file, err := os.Create(*tracePath)
		if err != nil {
			fatal(err)
		}
		defer file.Close()
		trace = file
	}
	fmt.Printf("plan: meter=%s queue IRQs %v, candidates %s, for %s (applies nothing)\n",
		source, irqs, cpulist.Format(candidates), *duration)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration+cfg.Tick/2)
	defer cancel()
	ticker := time.NewTicker(cfg.Tick)
	defer ticker.Stop()
	ticks := make(chan time.Time)
	go func() {
		defer close(ticks)
		ticks <- time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				ticks <- now
			}
		}
	}()
	readCounts := func() (map[int]uint64, error) { return totalIRQCounts("/", irqs) }
	if err := planLoop(m, readCounts, irqs, ticks, sizerParams(cfg.Sizer, len(irqs)), state, candidates, os.Stdout, trace); err != nil {
		fatal(err)
	}
}

// planLoop reads the meter and IRQ counts on every tick, runs the sizer and
// prints the result. The first tick only takes the starting sample.
func planLoop(m meter.Meter, readCounts func() (map[int]uint64, error), irqs []int, ticks <-chan time.Time,
	p sizer.Params, state *sizer.State, candidates []int, out, trace io.Writer) error {
	var prev meter.Sample
	var prevCounts map[int]uint64
	var start time.Time
	header := false
	for now := range ticks {
		cur, err := m.Read()
		if err != nil {
			return err
		}
		counts, err := readCounts()
		if err != nil {
			return err
		}
		if prevCounts == nil {
			prev, prevCounts, start = cur, counts, now
			continue
		}
		load := meter.Busy(prev, cur)
		share := queueShares(irqs, prevCounts, counts)
		if !header {
			writeTraceHeader(trace, len(load), irqs)
			header = true
		}
		writeTraceRow(trace, now.Sub(start), load, irqs, share)
		prev, prevCounts = cur, counts

		total := 0.0
		for _, l := range load {
			total += l
		}
		fmt.Fprintf(out, "t=%4.0fs total=%.2f CPUs %s\n", now.Sub(start).Seconds(), total, busyList(load, state.NetCPUs))
		if plan, changed := sizer.Decide(p, state, now, load, share, candidates); changed {
			fmt.Fprintf(out, "PLAN %s net=%s queues=%s\n", plan.Reason, cpulist.Format(plan.NetCPUs), queueList(plan.QueueCPU))
		}
	}
	return nil
}

// queueShares is each IRQ's share of the interrupts between two count reads.
func queueShares(irqs []int, prev, cur map[int]uint64) map[int]float64 {
	share := make(map[int]float64, len(irqs))
	var sum float64
	for _, q := range irqs {
		if cur[q] >= prev[q] {
			share[q] = float64(cur[q] - prev[q])
			sum += share[q]
		}
	}
	for q := range share {
		if sum > 0 {
			share[q] /= sum
		}
	}
	return share
}

func writeTraceHeader(w io.Writer, cpus int, irqs []int) {
	cols := []string{"t"}
	for c := 0; c < cpus; c++ {
		cols = append(cols, fmt.Sprintf("cpu%d", c))
	}
	for _, q := range irqs {
		cols = append(cols, fmt.Sprintf("irq%d", q))
	}
	fmt.Fprintln(w, strings.Join(cols, ","))
}

func writeTraceRow(w io.Writer, t time.Duration, load []float64, irqs []int, share map[int]float64) {
	cols := []string{fmt.Sprintf("%.1f", t.Seconds())}
	for _, l := range load {
		cols = append(cols, fmt.Sprintf("%.3f", l))
	}
	for _, q := range irqs {
		cols = append(cols, fmt.Sprintf("%.3f", share[q]))
	}
	fmt.Fprintln(w, strings.Join(cols, ","))
}

// busyList shows the busy fraction of the planned IRQ CPUs, or of every CPU
// above 5% before the first plan.
func busyList(load []float64, netCPUs []int) string {
	var parts []string
	show := map[int]bool{}
	for _, c := range netCPUs {
		show[c] = true
	}
	for c, l := range load {
		if show[c] || (len(netCPUs) == 0 && l >= 0.05) {
			parts = append(parts, fmt.Sprintf("%d:%.2f", c, l))
		}
	}
	return "busy[" + strings.Join(parts, " ") + "]"
}

func queueList(assign map[int]int) string {
	irqs := make([]int, 0, len(assign))
	for q := range assign {
		irqs = append(irqs, q)
	}
	sort.Ints(irqs)
	parts := make([]string, len(irqs))
	for i, q := range irqs {
		parts[i] = fmt.Sprintf("%d:%d", q, assign[q])
	}
	return strings.Join(parts, ",")
}

// totalIRQCounts is each IRQ's cumulative interrupt count summed over CPUs.
func totalIRQCounts(root string, irqs []int) (map[int]uint64, error) {
	perCPU, err := nic.ReadIRQCounts(root, irqs)
	if err != nil {
		return nil, err
	}
	total := make(map[int]uint64, len(perCPU))
	for irq, counts := range perCPU {
		for _, n := range counts {
			total[irq] += n
		}
	}
	return total, nil
}

// candidateCPUs is every online CPU on the NIC's NUMA node, ascending.
func candidateCPUs(root, dev string) ([]int, error) {
	node, err := topology.NICNUMANode(root, dev)
	if err != nil {
		return nil, err
	}
	cpus, err := topology.DiscoverCPUTopology(filepath.Join(root, "sys/devices/system"))
	if err != nil {
		return nil, err
	}
	var out []int
	for _, c := range cpus {
		if c.Online && c.NUMANode == node {
			out = append(out, c.ID)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no online CPU on NUMA node %d of %s", node, dev)
	}
	return out, nil
}

// openMeter starts the configured meter source.
func openMeter(cfg config.DaemonConfig, irqs []int) (meter.Meter, meter.Source, error) {
	source := meter.Source(cfg.Meter)
	if cfg.Meter == config.MeterAuto {
		source = meter.Detect("/")
	}
	if source == meter.SourceProc {
		m, err := meter.NewProc("/")
		return m, source, err
	}
	m, err := meter.NewBPF(filepath.Join(cfg.AssetDir, "meter.bpf.o"), irqs, cfg.MeterIRQCost)
	return m, source, err
}

func sizerParams(c config.SizerConfig, queues int) sizer.Params {
	maxNet := c.MaxNet
	if maxNet <= 0 || maxNet > queues {
		maxNet = queues
	}
	return sizer.Params{
		TargetUtil: c.TargetUtil, GrowAbove: c.GrowAbove, GrowAfter: c.GrowAfter,
		ShrinkMargin: c.ShrinkMargin, ShrinkAfter: c.ShrinkAfter, MinDwell: c.MinDwell,
		MinNet: c.MinNet, MaxNet: maxNet, MoveImbalance: c.MoveImbalance,
	}
}
