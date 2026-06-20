package controller

import (
	"context"
	"net"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"

	internal "github.com/shreeyash-ugale/kernel-relay/internal/k8s"
)

type PodSynchronizer interface {
	SyncPod(context.Context, internal.PodInfo) error
	DeletePod(context.Context, internal.PodInfo) error
}

// DefaultResyncPeriod re-runs SyncPod for every Pod on this interval. A resync
// moves tasks forked since the last sync into SCHED_EXT and retries Pods whose
// earlier sync failed.
const DefaultResyncPeriod = 15 * time.Second

// Controller reconciles only opt-in Pods assigned to its local node.
type Controller struct {
	NodeName     string
	Reconciler   PodSynchronizer
	ResyncPeriod time.Duration
	// OnError receives sync and delete failures; operation is "sync" or "delete".
	OnError func(operation string, pod internal.PodInfo, err error)
}

func (c Controller) Run(ctx context.Context, client kubernetes.Interface) error {
	resync := c.ResyncPeriod
	if resync == 0 {
		resync = DefaultResyncPeriod
	}
	// Watch only this node's Pods; the API server filters the stream.
	factory := informers.NewSharedInformerFactoryWithOptions(client, resync,
		informers.WithTweakListOptions(func(options *metav1.ListOptions) {
			options.FieldSelector = fields.OneTermEqualSelector("spec.nodeName", c.NodeName).String()
		}))
	informer := factory.Core().V1().Pods().Informer()
	if _, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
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
	}); err != nil {
		return err
	}
	factory.Start(ctx.Done())
	defer factory.Shutdown()
	// WaitForCacheSync fails only when ctx ends, which is a normal shutdown.
	cache.WaitForCacheSync(ctx.Done(), informer.HasSynced)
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
			if err := c.Reconciler.SyncPod(context.Background(), pod); err != nil && c.OnError != nil {
				c.OnError("sync", pod, err)
			}
		}
	}
}

func (c Controller) delete(pod internal.PodInfo) {
	if c.Reconciler != nil {
		if err := c.Reconciler.DeletePod(context.Background(), pod); err != nil && c.OnError != nil {
			c.OnError("delete", pod, err)
		}
	}
}

func convert(pod *corev1.Pod) internal.PodInfo {
	if pod == nil {
		return internal.PodInfo{}
	}
	info := internal.PodInfo{Name: pod.Name, Namespace: pod.Namespace, UID: string(pod.UID), IP: net.ParseIP(pod.Status.PodIP), Phase: string(pod.Status.Phase), NodeName: pod.Spec.NodeName, Annotations: pod.Annotations, HostNetwork: pod.Spec.HostNetwork}
	for _, address := range pod.Status.PodIPs {
		if ip := net.ParseIP(address.IP); ip != nil {
			info.PodIPs = append(info.PodIPs, ip)
		}
	}
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Running == nil || status.ContainerID == "" {
			continue
		}
		id := status.ContainerID
		if i := strings.Index(id, "://"); i >= 0 {
			id = id[i+3:]
		}
		info.ContainerIDs = append(info.ContainerIDs, id)
	}
	return info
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
