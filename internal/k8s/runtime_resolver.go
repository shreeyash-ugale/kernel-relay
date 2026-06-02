package k8s

import (
	"context"
	"fmt"
)

// ContainerPIDResolver resolves the runtime process hosting a Kubernetes Pod.
type ContainerPIDResolver interface {
	ResolveContainerPID(context.Context, string) (int, error)
}

// RuntimeCgroupResolver resolves a Pod through containerd CRI and then reads
// the unified leaf cgroup inode used by sched_ext task lookup.
type RuntimeCgroupResolver struct{ Runtime ContainerPIDResolver }

func (r RuntimeCgroupResolver) ResolveCgroupID(ctx context.Context, podUID string) (uint64, error) {
	if r.Runtime == nil {
		return 0, fmt.Errorf("runtime PID resolver is required")
	}
	pid, err := r.Runtime.ResolveContainerPID(ctx, podUID)
	if err != nil {
		return 0, fmt.Errorf("resolve runtime PID: %w", err)
	}
	if pid <= 0 {
		return 0, fmt.Errorf("runtime returned invalid PID %d", pid)
	}
	return ResolveProcessCgroupID(pid)
}
