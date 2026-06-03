package controller

import (
	"context"
	"net"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	internal "github.com/shreeyash-ugale/kernel-relay/internal/k8s"
)

type PodSynchronizer interface {
	SyncPod(context.Context, internal.PodInfo) error
	DeletePod(context.Context, internal.PodInfo) error
}

// Controller reconciles only opt-in Pods assigned to its local node.
type Controller struct {
	NodeName   string
	Reconciler PodSynchronizer
}

func (c Controller) Run(ctx context.Context, client kubernetes.Interface) error {
	factory := informers.NewSharedInformerFactory(client, 0)
	informer := factory.Core().V1().Pods().Informer()
	informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			if pod, ok := obj.(*corev1.Pod); ok {
				c.HandleUpdate(nil, pod)
			}
		},
		UpdateFunc: func(oldObj, newObj interface{}) {
			oldPod, _ := oldObj.(*corev1.Pod)
			newPod, _ := newObj.(*corev1.Pod)
			c.HandleUpdate(oldPod, newPod)
		},
		DeleteFunc: func(obj interface{}) {
			if pod := deletedPod(obj); pod != nil {
				c.delete(convert(pod))
			}
		},
	})
	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), informer.HasSynced) {
		return context.Canceled
	}
	<-ctx.Done()
	return nil
}

func (c Controller) HandleUpdate(oldPod, newPod *corev1.Pod) {
	if oldPod != nil {
		old := convert(oldPod)
		newEligible := newPod != nil && internal.Eligible(convert(newPod), c.NodeName)
		if internal.Eligible(old, c.NodeName) && (!newEligible || !old.IP.Equal(convert(newPod).IP)) {
			c.delete(old)
		}
	}
	if newPod != nil {
		pod := convert(newPod)
		if internal.Eligible(pod, c.NodeName) && c.Reconciler != nil {
			_ = c.Reconciler.SyncPod(context.Background(), pod)
		}
	}
}

func (c Controller) delete(pod internal.PodInfo) {
	if c.Reconciler != nil {
		_ = c.Reconciler.DeletePod(context.Background(), pod)
	}
}

func convert(pod *corev1.Pod) internal.PodInfo {
	if pod == nil {
		return internal.PodInfo{}
	}
	return internal.PodInfo{Name: pod.Name, Namespace: pod.Namespace, UID: string(pod.UID), IP: net.ParseIP(pod.Status.PodIP), Phase: string(pod.Status.Phase), NodeName: pod.Spec.NodeName, Annotations: pod.Annotations}
}

func deletedPod(obj interface{}) *corev1.Pod {
	if pod, ok := obj.(*corev1.Pod); ok {
		return pod
	}
	if tombstone, ok := obj.(cache.DeletedFinalStateUnknown); ok {
		pod, _ := tombstone.Obj.(*corev1.Pod)
		return pod
	}
	return nil
}
