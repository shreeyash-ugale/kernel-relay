package k8s

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
)

// WorkloadCgroupResolver resolves the cgroup-v2 inode used by the BPF maps.
type WorkloadCgroupResolver interface {
	ResolveCgroupID(context.Context, string) (uint64, error)
}

// PodIPWorkloadMap is the minimal map contract needed by the Pod reconciler. A
// production adapter may use bpftool, cilium/ebpf, or another BPF map client.
type PodIPWorkloadMap interface {
	PutPodIP(uint32, uint64) error
	DeletePodIP(uint32) error
}

// Reconciler keeps the Pod-IP-to-leaf-cgroup mapping synchronized with BPF.
type Reconciler struct {
	Resolver WorkloadCgroupResolver
	Maps     PodIPWorkloadMap
}

func (r Reconciler) SyncPod(ctx context.Context, pod PodInfo) error {
	if pod.Phase != "Running" || pod.IP.To4() == nil {
		return nil
	}
	if r.Resolver == nil || r.Maps == nil {
		return fmt.Errorf("cgroup resolver and IPv4 map are required")
	}
	id, err := r.Resolver.ResolveCgroupID(ctx, pod.UID)
	if err != nil {
		return fmt.Errorf("resolve cgroup for Pod %s: %w", pod.UID, err)
	}
	if id == 0 {
		return fmt.Errorf("resolve cgroup for Pod %s: zero cgroup ID", pod.UID)
	}
	return r.Maps.PutPodIP(IPv4Key(pod.IP), id)
}

func (r Reconciler) DeletePod(_ context.Context, pod PodInfo) error {
	if pod.IP.To4() == nil {
		return nil
	}
	if r.Maps == nil {
		return fmt.Errorf("IPv4 map is required")
	}
	return r.Maps.DeletePodIP(IPv4Key(pod.IP))
}

// IPv4Key retains IPv4's network byte order in the native-endian BPF key.
func IPv4Key(ip net.IP) uint32 { return binary.LittleEndian.Uint32(ip.To4()) }
