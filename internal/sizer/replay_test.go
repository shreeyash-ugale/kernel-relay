package sizer

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// trace is a recorded `kernel-relay plan --trace` file: one row per tick with
// each CPU's network-busy fraction and each queue IRQ's interrupt share.
type trace struct {
	at    []time.Duration
	load  [][]float64
	share []map[int]float64
}

func loadTrace(t *testing.T, path string) trace {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var tr trace
	var cpus int
	var irqs []int
	scanner := bufio.NewScanner(file)
	for line := 0; scanner.Scan(); line++ {
		cols := strings.Split(strings.TrimSpace(scanner.Text()), ",")
		if line == 0 {
			for _, c := range cols[1:] {
				switch {
				case strings.HasPrefix(c, "cpu"):
					cpus++
				case strings.HasPrefix(c, "irq"):
					n, _ := strconv.Atoi(strings.TrimPrefix(c, "irq"))
					irqs = append(irqs, n)
				}
			}
			continue
		}
		if len(cols) != 1+cpus+len(irqs) {
			t.Fatalf("%s:%d: %d columns, header has %d", path, line+1, len(cols), 1+cpus+len(irqs))
		}
		vals := make([]float64, len(cols))
		for i, c := range cols {
			if vals[i], err = strconv.ParseFloat(c, 64); err != nil {
				t.Fatalf("%s:%d: %v", path, line+1, err)
			}
		}
		tr.at = append(tr.at, time.Duration(vals[0]*float64(time.Second)))
		tr.load = append(tr.load, vals[1:1+cpus])
		share := map[int]float64{}
		for i, q := range irqs {
			share[q] = vals[1+cpus+i]
		}
		tr.share = append(tr.share, share)
	}
	return tr
}

// replay runs Decide over a trace and returns every plan it made.
func replay(p Params, tr trace, candidates []int) []Plan {
	var plans []Plan
	s := &State{}
	for i := range tr.at {
		if plan, changed := Decide(p, s, t0.Add(tr.at[i]), tr.load[i], tr.share[i], candidates); changed {
			plans = append(plans, plan)
		}
	}
	return plans
}

func describe(plans []Plan) string {
	var b strings.Builder
	for _, p := range plans {
		fmt.Fprintf(&b, "%s:%v ", p.Reason, p.NetCPUs)
	}
	return b.String()
}

func TestReplaySynthetic(t *testing.T) {
	plans := replay(defaults(), loadTrace(t, "testdata/synthetic-2.5cpus.csv"), cands)
	if len(plans) != 1 || plans[0].Reason != "init" || len(plans[0].NetCPUs) != 3 {
		t.Fatalf("want one init plan with 3 CPUs, got %s", describe(plans))
	}
}

// TestReplayDUT replays 40 s traces recorded on the DUT with `kernel-relay
// plan` (default IRQ placement, nginx under wrk). The spec's hand-tuned
// optimum at 112 connections is 3 IRQ CPUs. Each trace must give exactly one
// plan (init), with no flapping afterwards.
func TestReplayDUT(t *testing.T) {
	for file, want := range map[string]int{
		"dut-8workers-30conn.csv":   2, // ~1.6 CPUs of network work, 110k req/s
		"dut-8workers-112conn.csv":  3, // ~1.75 CPUs, 223k req/s
		"dut-8workers-256conn.csv":  3, // ~1.77 CPUs, 217k req/s
		"dut-16workers-112conn.csv": 3, // ~2.25 CPUs, 295k req/s
	} {
		plans := replay(defaults(), loadTrace(t, "testdata/"+file), cands)
		if len(plans) != 1 || plans[0].Reason != "init" || len(plans[0].NetCPUs) != want {
			t.Errorf("%s: want one init plan with %d CPUs, got %s", file, want, describe(plans))
		}
	}
}
