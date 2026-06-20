// Package sched moves tasks into and out of the SCHED_EXT scheduling class.
package sched

// Scheduling policies accepted by SetPolicy.
const (
	PolicyOther uint32 = 0 // SCHED_OTHER
	PolicyExt   uint32 = 7 // SCHED_EXT
)

// Setter applies a scheduling policy to one task.
type Setter struct{}

// SetPolicy applies policy to the task (thread) tid. A task that has already
// exited is not an error: workloads fork and reap threads continuously.
func (Setter) SetPolicy(tid int, policy uint32) error { return SetPolicy(tid, policy) }
