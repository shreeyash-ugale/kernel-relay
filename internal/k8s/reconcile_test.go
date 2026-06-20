package k8s

import (
	"context"
	"net"
	"testing"
)

type fakeMaps struct {
	podIPs map[uint32]uint64
	leaves map[uint64]uint64
}

func newFakeMaps() *fakeMaps {
	return &fakeMaps{podIPs: map[uint32]uint64{}, leaves: map[uint64]uint64{}}
}
func (m *fakeMaps) PutPodIP(key uint32, value uint64) error { m.podIPs[key] = value; return nil }
func (m *fakeMaps) DeletePodIP(key uint32) error            { delete(m.podIPs, key); return nil }
func (m *fakeMaps) PutLeafCgroup(id, value uint64) error    { m.leaves[id] = value; return nil }
func (m *fakeMaps) DeleteLeafCgroup(id uint64) error        { delete(m.leaves, id); return nil }

type fakePolicy map[int]uint32

func (p fakePolicy) SetPolicy(tid int, policy uint32) error { p[tid] = policy; return nil }

type fakeResolver map[string][]LeafCgroup // by Pod UID

func (r fakeResolver) LeafCgroups(_ context.Context, pod PodInfo) ([]LeafCgroup, error) {
	return r[pod.UID], nil
}

func fakeThreads(path string) ([]int, error) {
	return map[string][]int{"/cg/app": {100, 101}, "/cg/side": {200}, "/cg/new": {300}}[path], nil
}

type harness struct {
	maps     *fakeMaps
	policy   fakePolicy
	resolver fakeResolver
	managed  int
	r        *Reconciler
}

func newHarness() *harness {
	h := &harness{maps: newFakeMaps(), policy: fakePolicy{}, resolver: fakeResolver{
		"uid-a": {{Path: "/cg/app", ID: 7}, {Path: "/cg/side", ID: 8}},
		"uid-b": {{Path: "/cg/new", ID: 9}},
	}}
	h.r = &Reconciler{Resolver: h.resolver, Maps: h.maps, Policy: h.policy, Threads: fakeThreads,
		HostIPs:         func() ([]net.IP, error) { return []net.IP{net.ParseIP("192.168.10.1"), net.ParseIP("fe80::1")}, nil },
		OnManagedChange: func(n int) { h.managed = n }}
	return h
}

func TestSyncPodWritesMapsAndMovesTasksToSchedExt(t *testing.T) {
	h := newHarness()
	pod := PodInfo{UID: "uid-a", Phase: "Running", PodIPs: []net.IP{net.ParseIP("10.42.0.7"), net.ParseIP("fd00::7")}}
	if err := h.r.SyncPod(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	if len(h.maps.podIPs) != 1 || h.maps.podIPs[IPv4Key(net.ParseIP("10.42.0.7"))] != 7 {
		t.Fatalf("pod_ip_to_workload=%v", h.maps.podIPs)
	}
	if h.maps.leaves[7] != 7 || h.maps.leaves[8] != 7 {
		t.Fatalf("leaf_cgroup_to_workload=%v", h.maps.leaves)
	}
	for _, tid := range []int{100, 101, 200} {
		if h.policy[tid] != 7 {
			t.Fatalf("tid %d policy=%d, want SCHED_EXT", tid, h.policy[tid])
		}
	}
	if h.managed != 1 {
		t.Fatalf("managed=%d", h.managed)
	}

	if err := h.r.DeletePod(context.Background(), PodInfo{UID: "uid-a"}); err != nil {
		t.Fatal(err)
	}
	if len(h.maps.podIPs) != 0 || len(h.maps.leaves) != 0 {
		t.Fatalf("maps not cleared: %v %v", h.maps.podIPs, h.maps.leaves)
	}
	for _, tid := range []int{100, 101, 200} {
		if h.policy[tid] != 0 {
			t.Fatalf("tid %d policy=%d, want SCHED_OTHER", tid, h.policy[tid])
		}
	}
	if h.managed != 0 {
		t.Fatalf("managed=%d", h.managed)
	}
}

func TestHostNetworkPodsUseHostIPv4AndShareTheKey(t *testing.T) {
	h := newHarness()
	node := net.ParseIP("2001:db8::1") // status.podIPs of a hostNetwork Pod on an IPv6 node
	a := PodInfo{UID: "uid-a", Phase: "Running", HostNetwork: true, PodIPs: []net.IP{node}}
	b := PodInfo{UID: "uid-b", Phase: "Running", HostNetwork: true, PodIPs: []net.IP{node}}
	for _, pod := range []PodInfo{a, b} {
		if err := h.r.SyncPod(context.Background(), pod); err != nil {
			t.Fatal(err)
		}
	}
	key := IPv4Key(net.ParseIP("192.168.10.1"))
	if _, ok := h.maps.podIPs[key]; !ok || len(h.maps.podIPs) != 1 {
		t.Fatalf("pod_ip_to_workload=%v", h.maps.podIPs)
	}
	if err := h.r.DeletePod(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.maps.podIPs[key]; !ok {
		t.Fatal("deleting one hostNetwork Pod removed the address another still uses")
	}
	if err := h.r.ReleaseAll(); err != nil {
		t.Fatal(err)
	}
	if len(h.maps.podIPs) != 0 || len(h.maps.leaves) != 0 || h.policy[300] != 0 || h.managed != 0 {
		t.Fatalf("ReleaseAll left state: %v %v %v", h.maps.podIPs, h.maps.leaves, h.policy)
	}
}

func TestResyncDropsReplacedContainerCgroup(t *testing.T) {
	h := newHarness()
	pod := PodInfo{UID: "uid-a", Phase: "Running", IP: net.ParseIP("10.42.0.7")}
	if err := h.r.SyncPod(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	h.resolver["uid-a"] = []LeafCgroup{{Path: "/cg/new", ID: 9}} // container restarted
	if err := h.r.SyncPod(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	if len(h.maps.leaves) != 1 || h.maps.leaves[9] != 9 {
		t.Fatalf("leaf_cgroup_to_workload=%v", h.maps.leaves)
	}
	if h.policy[300] != 7 || h.managed != 1 {
		t.Fatalf("policy=%v managed=%d", h.policy, h.managed)
	}
}

func TestReconcilerSkipsUnschedulablePod(t *testing.T) {
	h := newHarness()
	if err := h.r.SyncPod(context.Background(), PodInfo{UID: "uid-a", Phase: "Pending"}); err != nil {
		t.Fatal(err)
	}
	if len(h.maps.leaves) != 0 || h.managed != 0 {
		t.Fatalf("unexpected state: %v", h.maps.leaves)
	}
}

func TestSyncPodRejectsPodWithoutIPv4(t *testing.T) {
	h := newHarness()
	pod := PodInfo{UID: "uid-a", Phase: "Running", PodIPs: []net.IP{net.ParseIP("fd00::7")}}
	if err := h.r.SyncPod(context.Background(), pod); err == nil {
		t.Fatal("expected an error for an IPv6-only Pod")
	}
}
