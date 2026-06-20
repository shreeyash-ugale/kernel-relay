package k8s

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/shreeyash-ugale/kernel-relay/internal/sched"
)

// LeafResolver finds the leaf container cgroups of a Pod.
type LeafResolver interface {
	LeafCgroups(context.Context, PodInfo) ([]LeafCgroup, error)
}

// WorkloadMaps is the map contract needed by the Pod reconciler: the XDP
// informant's Pod-IP filter and the leaf-cgroup set that the acceptor and the
// scheduler use to recognise workload tasks.
type WorkloadMaps interface {
	PutPodIP(key uint32, workload uint64) error
	DeletePodIP(key uint32) error
	PutLeafCgroup(cgroupID, workload uint64) error
	DeleteLeafCgroup(cgroupID uint64) error
}

// PolicySetter changes one task's scheduling policy.
type PolicySetter interface {
	SetPolicy(tid int, policy uint32) error
}

// Reconciler makes an opted-in Pod a managed workload: it writes the Pod's
// IPv4 addresses and leaf container cgroups into the BPF maps and moves every
// task in those cgroups into SCHED_EXT. The scheduler runs with
// SCX_OPS_SWITCH_PARTIAL, so tasks it is not handed explicitly stay on the
// fair class. DeletePod reverses all three.
//
// SyncPod is idempotent and is re-run on informer resyncs, which picks up
// tasks forked after the first sync and containers that restarted.
type Reconciler struct {
	Resolver LeafResolver
	Maps     WorkloadMaps
	Policy   PolicySetter
	// Threads lists task IDs in a cgroup; nil selects CgroupThreads.
	Threads func(cgroupPath string) ([]int, error)
	// HostIPs returns the addresses a hostNetwork Pod receives on. Their
	// status.podIPs is the node's InternalIP, which need not be the address
	// on the XDP interface.
	HostIPs func() ([]net.IP, error)
	// OnManagedChange reports the number of managed Pods after each change.
	OnManagedChange func(int)

	mu     sync.Mutex
	pods   map[string]managedPod // by Pod UID
	ipRefs map[uint32]int        // managed Pods per IPv4 key (hostNetwork Pods share one)
}

type managedPod struct {
	keys   []uint32
	leaves []LeafCgroup
}

func (r *Reconciler) SyncPod(ctx context.Context, pod PodInfo) error {
	if pod.Phase != "Running" {
		return nil
	}
	if r.Resolver == nil || r.Maps == nil || r.Policy == nil {
		return fmt.Errorf("cgroup resolver, workload maps, and policy setter are required")
	}
	leaves, err := r.Resolver.LeafCgroups(ctx, pod)
	if err != nil {
		return fmt.Errorf("resolve cgroups for Pod %s/%s: %w", pod.Namespace, pod.Name, err)
	}
	if len(leaves) == 0 || leaves[0].ID == 0 {
		return fmt.Errorf("resolve cgroups for Pod %s/%s: no leaf cgroup", pod.Namespace, pod.Name)
	}
	keys, err := r.ipv4Keys(pod)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return fmt.Errorf("Pod %s/%s has no IPv4 address", pod.Namespace, pod.Name)
	}
	workload := leaves[0].ID

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pods == nil {
		r.pods, r.ipRefs = map[string]managedPod{}, map[uint32]int{}
	}
	previous, known := r.pods[pod.UID]
	// Write the leaf set before the IP filter so XDP never hints a worker the
	// acceptor cannot yet attribute.
	var errs []error
	for _, leaf := range leaves {
		if err := r.Maps.PutLeafCgroup(leaf.ID, workload); err != nil {
			errs = append(errs, fmt.Errorf("leaf cgroup %d: %w", leaf.ID, err))
		}
	}
	for _, key := range keys {
		if err := r.Maps.PutPodIP(key, workload); err != nil {
			errs = append(errs, fmt.Errorf("Pod IP %#x: %w", key, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	for _, key := range keys {
		if !contains(previous.keys, key) {
			r.ipRefs[key]++
		}
	}
	// Drop what a restarted container or a changed address left behind.
	for _, leaf := range previous.leaves {
		if !hasLeaf(leaves, leaf.ID) {
			errs = append(errs, r.Maps.DeleteLeafCgroup(leaf.ID))
		}
	}
	for _, key := range previous.keys {
		if !contains(keys, key) {
			errs = append(errs, r.releaseKey(key))
		}
	}
	r.pods[pod.UID] = managedPod{keys: keys, leaves: leaves}
	if !known && r.OnManagedChange != nil {
		r.OnManagedChange(len(r.pods))
	}
	for _, leaf := range leaves {
		errs = append(errs, r.setLeafPolicy(leaf, sched.PolicyExt))
	}
	return errors.Join(errs...)
}

// DeletePod returns a managed Pod's tasks to SCHED_OTHER and removes its map
// entries. The Pod is looked up by UID, so a tombstone with a stale status is
// enough.
func (r *Reconciler) DeletePod(_ context.Context, pod PodInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	managed, ok := r.pods[pod.UID]
	if !ok {
		return nil
	}
	err := r.release(managed)
	delete(r.pods, pod.UID)
	if r.OnManagedChange != nil {
		r.OnManagedChange(len(r.pods))
	}
	return err
}

// ReleaseAll unmanages every Pod; the daemon calls it before it unloads the
// scheduler.
func (r *Reconciler) ReleaseAll() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var errs []error
	for uid, managed := range r.pods {
		errs = append(errs, r.release(managed))
		delete(r.pods, uid)
	}
	if r.OnManagedChange != nil {
		r.OnManagedChange(0)
	}
	return errors.Join(errs...)
}

// Managed returns the number of managed Pods.
func (r *Reconciler) Managed() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.pods)
}

func (r *Reconciler) release(managed managedPod) error {
	var errs []error
	for _, leaf := range managed.leaves {
		// The container may be gone already; its tasks then no longer exist.
		_ = r.setLeafPolicy(leaf, sched.PolicyOther)
		errs = append(errs, r.Maps.DeleteLeafCgroup(leaf.ID))
	}
	for _, key := range managed.keys {
		errs = append(errs, r.releaseKey(key))
	}
	return errors.Join(errs...)
}

func (r *Reconciler) releaseKey(key uint32) error {
	r.ipRefs[key]--
	if r.ipRefs[key] > 0 {
		return nil
	}
	delete(r.ipRefs, key)
	return r.Maps.DeletePodIP(key)
}

func (r *Reconciler) setLeafPolicy(leaf LeafCgroup, policy uint32) error {
	threads := r.Threads
	if threads == nil {
		threads = CgroupThreads
	}
	tids, err := threads(leaf.Path)
	if err != nil {
		return err
	}
	for _, tid := range tids {
		if err := r.Policy.SetPolicy(tid, policy); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reconciler) ipv4Keys(pod PodInfo) ([]uint32, error) {
	ips := pod.PodIPs
	if len(ips) == 0 && pod.IP != nil {
		ips = []net.IP{pod.IP}
	}
	if pod.HostNetwork && r.HostIPs != nil {
		hostIPs, err := r.HostIPs()
		if err != nil {
			return nil, fmt.Errorf("host addresses: %w", err)
		}
		ips = hostIPs
	}
	var keys []uint32
	for _, ip := range ips {
		if ip.To4() != nil && !contains(keys, IPv4Key(ip)) {
			keys = append(keys, IPv4Key(ip))
		}
	}
	return keys, nil
}

func contains(keys []uint32, key uint32) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

func hasLeaf(leaves []LeafCgroup, id uint64) bool {
	for _, leaf := range leaves {
		if leaf.ID == id {
			return true
		}
	}
	return false
}

// IPv4Key retains IPv4's network byte order in the native-endian BPF key.
func IPv4Key(ip net.IP) uint32 { return binary.LittleEndian.Uint32(ip.To4()) }
