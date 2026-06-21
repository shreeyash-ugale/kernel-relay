package k8s

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// LeafResolver finds the leaf container cgroups of a Pod.
type LeafResolver interface {
	LeafCgroups(context.Context, PodInfo) ([]LeafCgroup, error)
}

// View is an immutable snapshot of the opted-in (workload) Pods.
type View struct {
	pods map[string][]LeafCgroup // by Pod UID
}

// WorkloadLeaves returns every opted-in container cgroup, ordered by path.
func (v View) WorkloadLeaves() []LeafCgroup {
	var leaves []LeafCgroup
	for _, l := range v.pods {
		leaves = append(leaves, l...)
	}
	sort.Slice(leaves, func(i, j int) bool { return leaves[i].Path < leaves[j].Path })
	return leaves
}

// WorkloadLeafIDs returns the cgroup IDs of WorkloadLeaves, in the same order.
func (v View) WorkloadLeafIDs() []uint64 {
	leaves := v.WorkloadLeaves()
	ids := make([]uint64, len(leaves))
	for i, l := range leaves {
		ids[i] = l.ID
	}
	return ids
}

// WorkloadPods returns the number of opted-in Pods.
func (v View) WorkloadPods() int { return len(v.pods) }

// Registry tracks the opted-in Pods on this node and their container
// cgroups. It implements controller.PodSynchronizer; the controller forwards
// only eligible Pods. It writes nothing itself: the daemon reads View and
// applies the current CPU partition.
type Registry struct {
	Resolver LeafResolver
	// OnChange runs after the workload set changes, outside the lock.
	OnChange func(View)

	mu   sync.Mutex
	pods map[string][]LeafCgroup
}

// SyncPod records (or refreshes) a Running opted-in Pod's container cgroups.
func (r *Registry) SyncPod(ctx context.Context, pod PodInfo) error {
	if pod.Phase != "Running" {
		return nil
	}
	if r.Resolver == nil {
		return fmt.Errorf("cgroup resolver is required")
	}
	leaves, err := r.Resolver.LeafCgroups(ctx, pod)
	if err != nil {
		return fmt.Errorf("resolve cgroups for Pod %s/%s: %w", pod.Namespace, pod.Name, err)
	}
	r.mu.Lock()
	if r.pods == nil {
		r.pods = map[string][]LeafCgroup{}
	}
	changed := !sameLeaves(r.pods[pod.UID], leaves)
	r.pods[pod.UID] = leaves
	view := r.snapshot()
	r.mu.Unlock()
	if changed && r.OnChange != nil {
		r.OnChange(view)
	}
	return nil
}

// DeletePod forgets a Pod. A tombstone with only the UID is enough.
func (r *Registry) DeletePod(_ context.Context, pod PodInfo) error {
	r.mu.Lock()
	_, known := r.pods[pod.UID]
	delete(r.pods, pod.UID)
	view := r.snapshot()
	r.mu.Unlock()
	if known && r.OnChange != nil {
		r.OnChange(view)
	}
	return nil
}

// View returns a snapshot that is safe to use without locks.
func (r *Registry) View() View {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshot()
}

func (r *Registry) snapshot() View {
	pods := make(map[string][]LeafCgroup, len(r.pods))
	for uid, leaves := range r.pods {
		pods[uid] = append([]LeafCgroup(nil), leaves...)
	}
	return View{pods: pods}
}

func sameLeaves(a, b []LeafCgroup) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
