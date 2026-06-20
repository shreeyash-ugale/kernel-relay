package controller

import (
	"context"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	internal "github.com/shreeyash-ugale/kernel-relay/internal/k8s"
)

type lockedReconciler struct {
	mu              sync.Mutex
	synced, deleted []internal.PodInfo
}

func (r *lockedReconciler) SyncPod(_ context.Context, pod internal.PodInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.synced = append(r.synced, pod)
	return nil
}

func (r *lockedReconciler) DeletePod(_ context.Context, pod internal.PodInfo) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleted = append(r.deleted, pod)
	return nil
}

func (r *lockedReconciler) counts() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.synced), len(r.deleted)
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunSyncsOptedInPodAndDeletesItOnRemoval(t *testing.T) {
	p := pod("10.42.0.2", true)
	p.Spec.HostNetwork = true
	p.Status.PodIPs = []corev1.PodIP{{IP: "10.42.0.2"}, {IP: "fd00::2"}}
	p.Status.ContainerStatuses = []corev1.ContainerStatus{
		{Name: "app", ContainerID: "containerd://abc123", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
		{Name: "done", ContainerID: "containerd://old456", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}},
	}
	other := pod("10.42.0.9", false)
	other.Name, other.UID = "other", "other-uid"
	client := fake.NewSimpleClientset(p, other)
	r := &lockedReconciler{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errs := make(chan error, 1)
	go func() { errs <- Controller{NodeName: "node-a", Reconciler: r}.Run(ctx, client) }()

	waitFor(t, "sync", func() bool { s, _ := r.counts(); return s >= 1 })
	r.mu.Lock()
	got := r.synced[0]
	r.mu.Unlock()
	if !got.HostNetwork || len(got.PodIPs) != 2 || len(got.ContainerIDs) != 1 || got.ContainerIDs[0] != "abc123" {
		t.Fatalf("synced Pod=%#v", got)
	}

	if err := client.CoreV1().Pods("default").Delete(ctx, "api", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "delete", func() bool { _, d := r.counts(); return d == 1 })
	cancel()
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
}
