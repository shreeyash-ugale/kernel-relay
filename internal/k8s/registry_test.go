package k8s

import (
	"context"
	"reflect"
	"testing"
)

type fakeResolver map[string][]LeafCgroup // by Pod UID

func (r fakeResolver) LeafCgroups(_ context.Context, pod PodInfo) ([]LeafCgroup, error) {
	return r[pod.UID], nil
}

func TestRegistryTracksWorkloadLeavesAndReportsChanges(t *testing.T) {
	resolver := fakeResolver{
		"a": {{Path: "/cg/a/app", ID: 7}, {Path: "/cg/a/side", ID: 8}},
		"b": {{Path: "/cg/b/app", ID: 9}},
	}
	var changes []int
	r := &Registry{Resolver: resolver, OnChange: func(v View) { changes = append(changes, v.WorkloadPods()) }}

	for _, uid := range []string{"a", "b", "a"} { // the second "a" is a resync with no change
		if err := r.SyncPod(context.Background(), PodInfo{UID: uid, Phase: "Running"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.View().WorkloadLeafIDs(); !reflect.DeepEqual(got, []uint64{7, 8, 9}) {
		t.Fatalf("leaf IDs=%v", got)
	}
	resolver["a"] = []LeafCgroup{{Path: "/cg/a/app2", ID: 10}} // container restarted
	if err := r.SyncPod(context.Background(), PodInfo{UID: "a", Phase: "Running"}); err != nil {
		t.Fatal(err)
	}
	if err := r.DeletePod(context.Background(), PodInfo{UID: "b"}); err != nil {
		t.Fatal(err)
	}
	if got := r.View().WorkloadLeafIDs(); !reflect.DeepEqual(got, []uint64{10}) {
		t.Fatalf("leaf IDs after restart and delete=%v", got)
	}
	if !reflect.DeepEqual(changes, []int{1, 2, 2, 1}) {
		t.Fatalf("change notifications=%v", changes)
	}
}

func TestRegistryIgnoresPodsThatAreNotRunning(t *testing.T) {
	r := &Registry{Resolver: fakeResolver{"a": {{Path: "/cg/a", ID: 1}}}}
	if err := r.SyncPod(context.Background(), PodInfo{UID: "a", Phase: "Pending"}); err != nil {
		t.Fatal(err)
	}
	if err := r.DeletePod(context.Background(), PodInfo{UID: "unknown"}); err != nil {
		t.Fatal(err)
	}
	if r.View().WorkloadPods() != 0 {
		t.Fatal("non-running Pod was recorded")
	}
}
