package controller

import (
	"context"
	"net"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	internal "github.com/shreeyash-ugale/kernel-relay/internal/k8s"
)

type recordingReconciler struct{ synced, deleted []internal.PodInfo }

func (r *recordingReconciler) SyncPod(_ context.Context, pod internal.PodInfo) error {
	r.synced = append(r.synced, pod)
	return nil
}
func (r *recordingReconciler) DeletePod(_ context.Context, pod internal.PodInfo) error {
	r.deleted = append(r.deleted, pod)
	return nil
}

func TestHandleUpdateRemovesOldIPAndSyncsNewEligiblePod(t *testing.T) {
	r := &recordingReconciler{}
	c := Controller{NodeName: "node-a", Reconciler: r}
	oldPod := pod("10.42.0.2", true)
	newPod := pod("10.42.0.3", true)
	c.HandleUpdate(oldPod, newPod)
	if len(r.deleted) != 1 || !r.deleted[0].IP.Equal(net.ParseIP("10.42.0.2")) {
		t.Fatalf("deleted=%#v", r.deleted)
	}
	if len(r.synced) != 1 || !r.synced[0].IP.Equal(net.ParseIP("10.42.0.3")) {
		t.Fatalf("synced=%#v", r.synced)
	}
}

func TestHandleUpdateRemovesPodWhenOptInIsRemoved(t *testing.T) {
	r := &recordingReconciler{}
	c := Controller{NodeName: "node-a", Reconciler: r}
	oldPod := pod("10.42.0.2", true)
	newPod := pod("10.42.0.2", false)
	c.HandleUpdate(oldPod, newPod)
	if len(r.deleted) != 1 || len(r.synced) != 0 {
		t.Fatalf("synced=%d deleted=%d", len(r.synced), len(r.deleted))
	}
}

func pod(ip string, enabled bool) *corev1.Pod {
	annotations := map[string]string{}
	if enabled {
		annotations[internal.EnableAnnotation] = "true"
	}
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "default", UID: "pod-uid", Annotations: annotations}, Spec: corev1.PodSpec{NodeName: "node-a"}, Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: ip}}
}
