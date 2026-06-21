package sizer

import (
	"reflect"
	"testing"
	"time"
)

func defaults() Params {
	return Params{
		TargetUtil:    0.85,
		GrowAbove:     0.90,
		GrowAfter:     2 * time.Second,
		ShrinkMargin:  0.15,
		ShrinkAfter:   30 * time.Second,
		MinDwell:      10 * time.Second,
		MinNet:        1,
		MaxNet:        5,
		MoveImbalance: 0.20,
	}
}

var (
	cands  = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	queues = []int{78, 79, 80, 81, 82}
	t0     = time.Unix(1000, 0)
)

func equalShare() map[int]float64 {
	s := map[int]float64{}
	for _, q := range queues {
		s[q] = 0.2
	}
	return s
}

// load puts busy on the given CPUs and zero elsewhere.
func load(busy map[int]float64) []float64 {
	l := make([]float64, len(cands))
	for cpu, b := range busy {
		l[cpu] = b
	}
	return l
}

func TestWantedNet(t *testing.T) {
	p := defaults()
	for total, want := range map[float64]int{0: 1, 0.5: 1, 0.9: 2, 2.5: 3, 2.55: 3, 2.56: 4, 9: 5} {
		if got := wantedNet(total, p); got != want {
			t.Errorf("wantedNet(%v) = %d, want %d", total, got, want)
		}
	}
}

func TestPickNetCPUs(t *testing.T) {
	if got := pickNetCPUs(3, []int{4, 5, 6, 7}); !reflect.DeepEqual(got, []int{4, 5, 6}) {
		t.Fatalf("got %v", got)
	}
}

func cpuLoads(assign map[int]int, share map[int]float64) map[int]float64 {
	loads := map[int]float64{}
	for q, cpu := range assign {
		loads[cpu] += share[q]
	}
	return loads
}

func TestAssignQueuesPacksEvenly(t *testing.T) {
	share := equalShare()
	got := assignQueues(share, []int{0, 1, 2}, nil, 0.2)
	if len(got) != 5 {
		t.Fatalf("assigned %d queues", len(got))
	}
	loads := cpuLoads(got, share)
	if len(loads) != 3 {
		t.Fatalf("want all 3 CPUs used, got %v", loads)
	}
	for cpu, l := range loads {
		if l > 0.41 {
			t.Errorf("cpu %d carries %.2f, want <= 0.4 (2/2/1 packing)", cpu, l)
		}
	}
}

func TestAssignQueuesKeepsPlacement(t *testing.T) {
	prev := map[int]int{78: 0, 79: 1, 80: 2, 81: 0, 82: 1}
	got := assignQueues(equalShare(), []int{0, 1, 2}, prev, 0.2)
	if !reflect.DeepEqual(got, prev) {
		t.Fatalf("balanced placement moved: got %v", got)
	}
}

func TestAssignQueuesMovesOffRemovedCPU(t *testing.T) {
	prev := map[int]int{78: 0, 79: 1, 80: 2, 81: 0, 82: 1}
	got := assignQueues(equalShare(), []int{0, 1}, prev, 0.2)
	if got[80] == 2 {
		t.Fatalf("queue 80 left on removed CPU 2: %v", got)
	}
	if got[78] != 0 || got[79] != 1 {
		t.Errorf("queues on kept CPUs should stay: %v", got)
	}
}

func TestAssignQueuesFillsNewCPU(t *testing.T) {
	prev := map[int]int{78: 0, 79: 1, 80: 0, 81: 1, 82: 0}
	got := assignQueues(equalShare(), []int{0, 1, 2}, prev, 0.2)
	if len(cpuLoads(got, equalShare())) != 3 {
		t.Fatalf("new CPU 2 got no queue: %v", got)
	}
}

func TestDecideInitWaitsThreeTicks(t *testing.T) {
	p := defaults()
	s := &State{}
	l := load(map[int]float64{0: 0.8, 1: 0.8, 2: 0.6, 3: 0.2, 4: 0.1}) // total 2.5
	for i := 0; i < 2; i++ {
		if _, changed := Decide(p, s, t0.Add(time.Duration(i)*time.Second), l, equalShare(), cands); changed {
			t.Fatalf("tick %d: plan before 3 ticks", i)
		}
	}
	plan, changed := Decide(p, s, t0.Add(2*time.Second), l, equalShare(), cands)
	if !changed || plan.Reason != "init" {
		t.Fatalf("tick 3: changed=%v plan=%+v", changed, plan)
	}
	if !reflect.DeepEqual(plan.NetCPUs, []int{0, 1, 2}) {
		t.Fatalf("2.5 CPUs of network work: want IRQ CPUs [0 1 2], got %v", plan.NetCPUs)
	}
	if !reflect.DeepEqual(s.NetCPUs, plan.NetCPUs) || !s.LastChange.Equal(t0.Add(2*time.Second)) {
		t.Fatalf("state not updated: %+v", s)
	}
}

// settled returns a state that last changed long ago with IRQ CPUs cpus.
func settled(cpus []int) *State {
	qc := map[int]int{}
	for i, q := range queues {
		qc[q] = cpus[i%len(cpus)]
	}
	return &State{NetCPUs: cpus, QueueCPU: qc, LastChange: t0.Add(-time.Hour)}
}

func TestDecideGrowsAfterHotPeriod(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1})
	hot := load(map[int]float64{0: 0.97, 1: 0.95, 3: 0.3})
	if _, changed := Decide(p, s, t0, hot, equalShare(), cands); changed {
		t.Fatal("grew on the first hot tick")
	}
	if _, changed := Decide(p, s, t0.Add(time.Second), hot, equalShare(), cands); changed {
		t.Fatal("grew after 1 s; GrowAfter is 2 s")
	}
	plan, changed := Decide(p, s, t0.Add(2*time.Second), hot, equalShare(), cands)
	if !changed || plan.Reason != "grow" {
		t.Fatalf("changed=%v plan=%+v", changed, plan)
	}
	// total 2.22 -> wantedNet 3 = max(len+1, 3)
	if !reflect.DeepEqual(plan.NetCPUs, []int{0, 1, 2}) {
		t.Fatalf("got %v", plan.NetCPUs)
	}
}

func TestDecideHotStreakResetsWhenCool(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1})
	hot := load(map[int]float64{0: 0.97, 1: 0.95})
	ok := load(map[int]float64{0: 0.8, 1: 0.8})
	Decide(p, s, t0, hot, equalShare(), cands)
	Decide(p, s, t0.Add(time.Second), ok, equalShare(), cands)
	if _, changed := Decide(p, s, t0.Add(2*time.Second), hot, equalShare(), cands); changed {
		t.Fatal("grew although the hot streak was broken")
	}
}

func TestDecideShrinksOneStepAfterColdPeriod(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1, 2})
	cold := load(map[int]float64{0: 0.3, 1: 0.3, 2: 0.1}) // 0.7 / 2 = 0.35 < 0.70
	for sec := 0; sec < 30; sec++ {
		if _, changed := Decide(p, s, t0.Add(time.Duration(sec)*time.Second), cold, equalShare(), cands); changed {
			t.Fatalf("shrank after %d s; ShrinkAfter is 30 s", sec)
		}
	}
	plan, changed := Decide(p, s, t0.Add(30*time.Second), cold, equalShare(), cands)
	if !changed || plan.Reason != "shrink" || !reflect.DeepEqual(plan.NetCPUs, []int{0, 1}) {
		t.Fatalf("changed=%v plan=%+v", changed, plan)
	}
}

func TestDecideNeverShrinksBelowMinNet(t *testing.T) {
	p := defaults()
	s := settled([]int{0})
	idle := load(nil)
	for sec := 0; sec <= 60; sec++ {
		if _, changed := Decide(p, s, t0.Add(time.Duration(sec)*time.Second), idle, equalShare(), cands); changed {
			t.Fatal("changed a 1-CPU set at idle")
		}
	}
}

func TestDecideRespectsMinDwell(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1})
	s.LastChange = t0
	hot := load(map[int]float64{0: 0.99, 1: 0.99})
	for sec := 0; sec < 10; sec++ {
		if _, changed := Decide(p, s, t0.Add(time.Duration(sec)*time.Second), hot, equalShare(), cands); changed {
			t.Fatalf("changed %d s after the last change; MinDwell is 10 s", sec)
		}
	}
	if _, changed := Decide(p, s, t0.Add(10*time.Second), hot, equalShare(), cands); !changed {
		t.Fatal("did not grow once MinDwell passed")
	}
}

func TestDecideGrowCappedAtMaxNet(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1, 2, 3, 4})
	hot := load(map[int]float64{0: 1, 1: 1, 2: 1, 3: 1, 4: 1})
	for sec := 0; sec <= 5; sec++ {
		if _, changed := Decide(p, s, t0.Add(time.Duration(sec)*time.Second), hot, equalShare(), cands); changed {
			t.Fatal("grew past MaxNet")
		}
	}
}

func TestDecideRebalancesImbalancedQueues(t *testing.T) {
	p := defaults()
	s := &State{NetCPUs: []int{0, 1, 2}, QueueCPU: map[int]int{78: 0, 79: 0, 80: 0, 81: 1, 82: 2}, LastChange: t0.Add(-time.Hour)}
	l := load(map[int]float64{0: 0.85, 1: 0.3, 2: 0.3}) // spread 0.55 > 0.20
	plan, changed := Decide(p, s, t0, l, equalShare(), cands)
	if !changed || plan.Reason != "rebalance" {
		t.Fatalf("changed=%v plan=%+v", changed, plan)
	}
	if !reflect.DeepEqual(plan.NetCPUs, []int{0, 1, 2}) {
		t.Fatalf("rebalance changed the set: %v", plan.NetCPUs)
	}
	for cpu, l := range cpuLoads(plan.QueueCPU, equalShare()) {
		if l > 0.41 {
			t.Errorf("cpu %d still carries %.2f", cpu, l)
		}
	}
}

func TestDecideSteadyIsQuiet(t *testing.T) {
	p := defaults()
	s := settled([]int{0, 1, 2})
	l := load(map[int]float64{0: 0.8, 1: 0.85, 2: 0.7})
	for sec := 0; sec <= 120; sec++ {
		if plan, changed := Decide(p, s, t0.Add(time.Duration(sec)*time.Second), l, equalShare(), cands); changed {
			t.Fatalf("steady load changed the plan at %d s: %+v", sec, plan)
		}
	}
}
