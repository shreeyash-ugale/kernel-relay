// Package sizer decides how many CPUs should serve NIC queue interrupts, and
// which queue goes on which of them. It is a pure function of the measured
// load: no I/O, so it can be replayed against recorded traces.
package sizer

import (
	"math"
	"sort"
	"time"
)

// Params tunes the decision. See config.SizerConfig for the meaning of each.
type Params struct {
	TargetUtil    float64       // wanted average busy per IRQ CPU
	GrowAbove     float64       // per-CPU busy that triggers growth
	GrowAfter     time.Duration // how long a CPU must stay above GrowAbove
	ShrinkMargin  float64       // shrink when one CPU fewer stays below TargetUtil-ShrinkMargin
	ShrinkAfter   time.Duration // for this long
	MinDwell      time.Duration // between any two changes
	MinNet        int
	MaxNet        int // number of queues
	MoveImbalance float64
}

// State carries what Decide remembers between ticks. The zero value means
// "not started": Decide then waits initTicks ticks before the first plan.
type State struct {
	NetCPUs    []int
	QueueCPU   map[int]int // IRQ -> CPU
	LastChange time.Time
	HotSince   time.Time
	ColdSince  time.Time

	initTicks int
	initTotal float64
}

// Plan is a decided placement.
type Plan struct {
	NetCPUs  []int
	QueueCPU map[int]int
	Reason   string // "init", "grow", "shrink", "rebalance"
}

// initTicks is how many ticks of load the first plan averages.
const initTicks = 3

// Decide runs once per tick. load is the per-CPU network-busy fraction;
// queueShare is each IRQ's share of interrupts in the last tick; candidates
// are the CPUs on the NIC's NUMA node in ascending order. It updates s and
// returns changed=true only when the placement should change.
func Decide(p Params, s *State, now time.Time, load []float64,
	queueShare map[int]float64, candidates []int) (plan Plan, changed bool) {
	total := 0.0
	for _, l := range load {
		total += l
	}
	maxNet := min(p.MaxNet, len(candidates))

	if len(s.NetCPUs) == 0 {
		s.initTicks++
		s.initTotal += total
		if s.initTicks < initTicks {
			return Plan{}, false
		}
		n := min(wantedNet(s.initTotal/float64(s.initTicks), p), maxNet)
		return s.commit(now, "init", pickNetCPUs(n, candidates), queueShare, p)
	}

	busy := netBusy(load, s.NetCPUs)
	hot := false
	for _, b := range busy {
		hot = hot || b > p.GrowAbove
	}
	s.HotSince = streak(s.HotSince, hot, now)
	n := len(s.NetCPUs)
	cold := n > p.MinNet && total/float64(n-1) < p.TargetUtil-p.ShrinkMargin
	s.ColdSince = streak(s.ColdSince, cold, now)

	if now.Sub(s.LastChange) < p.MinDwell {
		return Plan{}, false
	}
	switch {
	case hot && now.Sub(s.HotSince) >= p.GrowAfter && n < maxNet:
		grown := min(max(n+1, wantedNet(total, p)), maxNet)
		return s.commit(now, "grow", pickNetCPUs(grown, candidates), queueShare, p)
	case cold && now.Sub(s.ColdSince) >= p.ShrinkAfter:
		return s.commit(now, "shrink", pickNetCPUs(n-1, candidates), queueShare, p)
	case spread(busy) > p.MoveImbalance:
		assign := assignQueues(shares(queueShare, s.QueueCPU), s.NetCPUs, s.QueueCPU, p.MoveImbalance)
		if sameAssignment(assign, s.QueueCPU) {
			return Plan{}, false
		}
		s.QueueCPU = assign
		s.LastChange = now
		return Plan{NetCPUs: s.NetCPUs, QueueCPU: assign, Reason: "rebalance"}, true
	}
	return Plan{}, false
}

// commit records a new IRQ CPU set and queue placement in s.
func (s *State) commit(now time.Time, reason string, cpus []int, queueShare map[int]float64, p Params) (Plan, bool) {
	assign := assignQueues(shares(queueShare, s.QueueCPU), cpus, s.QueueCPU, p.MoveImbalance)
	s.NetCPUs, s.QueueCPU, s.LastChange = cpus, assign, now
	s.HotSince, s.ColdSince = time.Time{}, time.Time{}
	return Plan{NetCPUs: cpus, QueueCPU: assign, Reason: reason}, true
}

// wantedNet is how many IRQ CPUs carry total CPUs of network work at
// TargetUtil each: ceil(total/TargetUtil), at least MinNet, at most MaxNet.
func wantedNet(total float64, p Params) int {
	n := int(math.Ceil(total/p.TargetUtil - 1e-9))
	return min(max(n, p.MinNet, 1), max(p.MaxNet, 1))
}

// pickNetCPUs takes the first n candidates. Low-numbered CPUs keep the IRQ
// set stable as it grows and shrinks.
func pickNetCPUs(n int, candidates []int) []int {
	return append([]int(nil), candidates[:min(n, len(candidates))]...)
}

// assignQueues places queues on cpus by greedy longest-processing-time packing
// on share. A queue stays on its previous CPU while that CPU is in the set and
// staying keeps the CPU within maxImbalance of the even share. Every CPU gets
// a queue when there are enough queues.
func assignQueues(share map[int]float64, cpus []int, prev map[int]int, maxImbalance float64) map[int]int {
	queues := make([]int, 0, len(share))
	total := 0.0
	for q, s := range share {
		queues = append(queues, q)
		total += s
	}
	sort.Slice(queues, func(i, j int) bool {
		if share[queues[i]] != share[queues[j]] {
			return share[queues[i]] > share[queues[j]]
		}
		return queues[i] < queues[j]
	})
	inSet := map[int]bool{}
	for _, c := range cpus {
		inSet[c] = true
	}
	limit := total/float64(len(cpus)) + maxImbalance
	assign := make(map[int]int, len(queues))
	loads := make(map[int]float64, len(cpus))
	count := make(map[int]int, len(cpus))
	var moving []int
	for _, q := range queues {
		if c, ok := prev[q]; ok && inSet[c] && loads[c]+share[q] <= limit+1e-9 {
			assign[q] = c
			loads[c] += share[q]
			count[c]++
			continue
		}
		moving = append(moving, q)
	}
	for _, q := range moving {
		c := leastLoaded(cpus, loads, count)
		assign[q] = c
		loads[c] += share[q]
		count[c]++
	}
	// Give every empty CPU the smallest queue of the busiest CPU with two or more.
	for _, c := range cpus {
		if count[c] > 0 {
			continue
		}
		donor, best := -1, -1.0
		for _, d := range cpus {
			if count[d] >= 2 && loads[d] > best {
				donor, best = d, loads[d]
			}
		}
		if donor < 0 {
			break
		}
		smallest := -1
		for _, q := range queues {
			if assign[q] == donor && (smallest < 0 || share[q] < share[smallest]) {
				smallest = q
			}
		}
		assign[smallest] = c
		loads[donor] -= share[smallest]
		loads[c] += share[smallest]
		count[donor]--
		count[c]++
	}
	return assign
}

func leastLoaded(cpus []int, loads map[int]float64, count map[int]int) int {
	best := cpus[0]
	for _, c := range cpus[1:] {
		if loads[c] < loads[best] || (loads[c] == loads[best] && count[c] < count[best]) {
			best = c
		}
	}
	return best
}

// shares returns queueShare, or equal shares for the known queues when the
// last tick saw no interrupts.
func shares(queueShare map[int]float64, known map[int]int) map[int]float64 {
	sum := 0.0
	for _, s := range queueShare {
		sum += s
	}
	if sum > 0 {
		return queueShare
	}
	queues := map[int]float64{}
	for q := range queueShare {
		queues[q] = 0
	}
	for q := range known {
		queues[q] = 0
	}
	for q := range queues {
		queues[q] = 1 / float64(len(queues))
	}
	return queues
}

func netBusy(load []float64, cpus []int) []float64 {
	busy := make([]float64, 0, len(cpus))
	for _, c := range cpus {
		if c < len(load) {
			busy = append(busy, load[c])
		}
	}
	return busy
}

func spread(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	lo, hi := values[0], values[0]
	for _, v := range values[1:] {
		lo, hi = min(lo, v), max(hi, v)
	}
	return hi - lo
}

// streak keeps since while cond holds, starts it at now when cond turns true,
// and clears it when cond is false.
func streak(since time.Time, cond bool, now time.Time) time.Time {
	switch {
	case !cond:
		return time.Time{}
	case since.IsZero():
		return now
	default:
		return since
	}
}

func sameAssignment(a, b map[int]int) bool {
	if len(a) != len(b) {
		return false
	}
	for q, c := range a {
		if b[q] != c {
			return false
		}
	}
	return true
}
