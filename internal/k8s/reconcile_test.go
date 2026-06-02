package k8s

import (
	"context"
	"net"
	"testing"
)

type recordingMap struct {
	key     uint32
	value   uint64
	deleted uint32
}

func (m *recordingMap) PutPodIP(key uint32, value uint64) error {
	m.key, m.value = key, value
	return nil
}

func (m *recordingMap) DeletePodIP(key uint32) error {
	m.deleted = key
	return nil
}

type fixedResolver struct{ id uint64 }

func (r fixedResolver) ResolveCgroupID(context.Context, string) (uint64, error) { return r.id, nil }

func TestReconcilerSyncPodMapsIPv4ToCgroup(t *testing.T) {
	updates := &recordingMap{}
	r := Reconciler{Resolver: fixedResolver{id: 42}, Maps: updates}
	pod := PodInfo{UID: "pod-uid", IP: net.ParseIP("10.42.0.7"), Phase: "Running"}

	if err := r.SyncPod(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	if updates.key != IPv4Key(pod.IP) || updates.value != 42 {
		t.Fatalf("map update = (%#x, %d), want (%#x, 42)", updates.key, updates.value, IPv4Key(pod.IP))
	}
}

func TestReconcilerDeletesKnownPodAddress(t *testing.T) {
	updates := &recordingMap{}
	r := Reconciler{Maps: updates}
	pod := PodInfo{IP: net.ParseIP("10.42.0.8")}

	if err := r.DeletePod(context.Background(), pod); err != nil {
		t.Fatal(err)
	}
	if updates.deleted != IPv4Key(pod.IP) {
		t.Fatalf("deleted %#x, want %#x", updates.deleted, IPv4Key(pod.IP))
	}
}

func TestReconcilerSkipsUnschedulablePod(t *testing.T) {
	updates := &recordingMap{}
	r := Reconciler{Resolver: fixedResolver{id: 42}, Maps: updates}
	if err := r.SyncPod(context.Background(), PodInfo{Phase: "Pending"}); err != nil {
		t.Fatal(err)
	}
	if updates.value != 0 {
		t.Fatalf("unexpected map update: %d", updates.value)
	}
}
