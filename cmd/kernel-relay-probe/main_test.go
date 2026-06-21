package main

import (
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestProbeBusy(t *testing.T) {
	base := map[int]float64{0: 100, 1: 200, 2: 100}
	rates := map[int]float64{0: 60, 1: 200, 2: 120}
	got, err := probeBusy(base, rates)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]float64{0: 0.4, 1: 0, 2: 0} // faster than baseline clamps to 0
	for cpu, w := range want {
		if math.Abs(got[cpu]-w) > 1e-9 {
			t.Errorf("cpu %d: got %v want %v", cpu, got[cpu], w)
		}
	}
	if _, err := probeBusy(map[int]float64{0: 1}, map[int]float64{3: 1}); err == nil {
		t.Error("expected an error for a CPU without a baseline")
	}
}

func TestBaselineRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "base.json")
	in := map[int]float64{0: 1.5e9, 7: 1.4e9}
	if err := saveBaseline(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := loadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("got %v want %v", out, in)
	}
}

func TestFitIRQCost(t *testing.T) {
	// 20 s window; probe says 0.10 more busy than the meter on each of two
	// CPUs, which took 1e6 NIC IRQs in total: 2 x 0.10 x 20 s / 1e6 = 4 us.
	busy := map[int]float64{0: 0.6, 1: 0.5}
	net := []float64{0.5, 0.4}
	irqs := []uint64{600000, 400000}
	got := fitIRQCost([]int{0, 1}, busy, net, irqs, 20*time.Second)
	if math.Abs(got.Seconds()*1e6-4) > 1e-6 {
		t.Fatalf("got %v, want 4us", got)
	}
	if fitIRQCost([]int{0}, busy, net, []uint64{0, 0}, time.Second) != 0 {
		t.Fatal("no IRQs must give 0")
	}
}
