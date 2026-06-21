package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cilium/ebpf"
	"golang.org/x/sys/unix"
)

// spin runs one SCHED_IDLE thread pinned to each CPU for d and returns each
// thread's loop iterations per second.
func spin(cpus []int, d time.Duration) (map[int]float64, error) {
	// Each spinner holds a P for the whole window. Without spare Ps the Go
	// scheduler time-slices spinners against the timer goroutine, and a
	// descheduled locked goroutine stops counting.
	if want := len(cpus) + 4; runtime.GOMAXPROCS(0) < want {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(want))
	}
	var stop atomic.Bool
	var wg sync.WaitGroup
	rates := make([]float64, len(cpus))
	errs := make([]error, len(cpus))
	ready := make(chan struct{}, len(cpus))
	for i, cpu := range cpus {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// The goroutine never unlocks, so its thread exits with it and the
			// SCHED_IDLE policy never leaks to other goroutines.
			runtime.LockOSThread()
			errs[i] = idleOn(cpu)
			ready <- struct{}{}
			if errs[i] != nil {
				return
			}
			// Each spinner times its own window: spinners start and see the
			// stop flag at different moments, so a shared window would credit
			// early starters with extra iterations.
			start := time.Now()
			var n uint64
			for !stop.Load() {
				n++
			}
			rates[i] = float64(n) / time.Since(start).Seconds()
		}()
	}
	for range cpus {
		<-ready
	}
	time.Sleep(d)
	stop.Store(true)
	wg.Wait()
	byCPU := make(map[int]float64, len(cpus))
	for i, cpu := range cpus {
		if errs[i] != nil {
			return nil, errs[i]
		}
		byCPU[cpu] = rates[i]
	}
	return byCPU, nil
}

// idleOn pins the calling thread to cpu and makes it SCHED_IDLE.
func idleOn(cpu int) error {
	var set unix.CPUSet
	set.Set(cpu)
	if err := unix.SchedSetaffinity(0, &set); err != nil {
		return fmt.Errorf("pin to CPU %d: %w", cpu, err)
	}
	attr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_IDLE}
	if err := unix.SchedSetAttr(0, &attr, 0); err != nil {
		return fmt.Errorf("SCHED_IDLE on CPU %d: %w", cpu, err)
	}
	return nil
}

func enableStats() (func() error, error) {
	closer, err := ebpf.EnableStats(unix.BPF_STATS_RUN_TIME)
	if err != nil {
		return nil, fmt.Errorf("enable BPF stats: %w", err)
	}
	return closer.Close, nil
}
