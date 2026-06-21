package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/shreeyash-ugale/kernel-relay/internal/meter"
	"github.com/shreeyash-ugale/kernel-relay/internal/sizer"
)

// fakeMeter adds perTick[cpu] seconds of network time per one-second tick.
type fakeMeter struct {
	at      time.Time
	ns      []uint64
	perTick []float64
}

func (f *fakeMeter) Read() (meter.Sample, error) {
	f.at = f.at.Add(time.Second)
	for cpu, s := range f.perTick {
		f.ns[cpu] += uint64(s * 1e9)
	}
	return meter.Sample{At: f.at, NetNS: append([]uint64(nil), f.ns...)}, nil
}

func (f *fakeMeter) Close() error { return nil }

func TestPlanLoopRecommendsThreeCPUsAt2_5(t *testing.T) {
	perTick := make([]float64, 16)
	perTick[0], perTick[1], perTick[2], perTick[3], perTick[4] = 0.8, 0.7, 0.5, 0.3, 0.2 // 2.5 CPUs
	m := &fakeMeter{at: time.Unix(0, 0), ns: make([]uint64, 16), perTick: perTick}
	irqs := []int{78, 79, 80, 81, 82}
	counts := map[int]uint64{}
	readCounts := func() (map[int]uint64, error) {
		out := map[int]uint64{}
		for _, q := range irqs {
			counts[q] += 1000
			out[q] = counts[q]
		}
		return out, nil
	}
	ticks := make(chan time.Time)
	go func() {
		for i := 1; i <= 5; i++ {
			ticks <- time.Unix(int64(i), 0)
		}
		close(ticks)
	}()
	var out, trace bytes.Buffer
	params := sizer.Params{TargetUtil: 0.85, GrowAbove: 0.9, GrowAfter: 2 * time.Second, ShrinkMargin: 0.15,
		ShrinkAfter: 30 * time.Second, MinDwell: 10 * time.Second, MinNet: 1, MaxNet: 5, MoveImbalance: 0.2}
	cands := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	state := &sizer.State{QueueCPU: map[int]int{78: 0, 79: 1, 80: 2, 81: 3, 82: 4}}
	if err := planLoop(m, readCounts, irqs, ticks, params, state, cands, &out, &trace); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PLAN init net=0-2") {
		t.Fatalf("no init plan on CPUs 0-2:\n%s", out.String())
	}
	if n := strings.Count(out.String(), "PLAN "); n != 1 {
		t.Fatalf("want exactly one plan, got %d:\n%s", n, out.String())
	}
	lines := strings.Split(strings.TrimSpace(trace.String()), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "t,cpu0,") || !strings.Contains(lines[0], ",irq82") {
		t.Fatalf("trace: header plus 4 rows expected:\n%s", trace.String())
	}
}
