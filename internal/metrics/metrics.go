package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"sync"
)

// Registry exposes the stable Prometheus surface for the node service.
type Registry struct {
	mu               sync.RWMutex
	schedulerEnabled bool
	managedPods      int
	hints            map[string]uint64
	failures         map[string]uint64
}

func New() *Registry {
	return &Registry{hints: make(map[string]uint64), failures: make(map[string]uint64)}
}

func (r *Registry) SetSchedulerEnabled(enabled bool) { r.mu.Lock(); defer r.mu.Unlock(); r.schedulerEnabled = enabled }
func (r *Registry) SetManagedPods(count int)         { r.mu.Lock(); defer r.mu.Unlock(); r.managedPods = count }
func (r *Registry) IncHint(result string)            { r.mu.Lock(); defer r.mu.Unlock(); r.hints[result]++ }
func (r *Registry) IncFailure(operation string)      { r.mu.Lock(); defer r.mu.Unlock(); r.failures[operation]++ }

func (r *Registry) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	value := 0
	if r.schedulerEnabled { value = 1 }
	fmt.Fprintf(w, "scx_direct_scheduler_enabled %d\n", value)
	fmt.Fprintf(w, "scx_direct_managed_pods %d\n", r.managedPods)
	writeCounters(w, "scx_direct_hints_total", "result", r.hints)
	writeCounters(w, "scx_direct_failures_total", "operation", r.failures)
}

func writeCounters(w http.ResponseWriter, name, label string, counters map[string]uint64) {
	keys := make([]string, 0, len(counters))
	for key := range counters { keys = append(keys, key) }
	sort.Strings(keys)
	for _, key := range keys { fmt.Fprintf(w, "%s{%s=\"%s\"} %d\n", name, label, key, counters[key]) }
}
