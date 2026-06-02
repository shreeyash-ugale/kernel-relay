package k8s

import (
	"context"
	"testing"
)

type fixedPIDResolver struct{ pid int }

func (r fixedPIDResolver) ResolveContainerPID(context.Context, string) (int, error) {
	return r.pid, nil
}

func TestRuntimeCgroupResolverRejectsInvalidRuntimePID(t *testing.T) {
	resolver := RuntimeCgroupResolver{Runtime: fixedPIDResolver{pid: 0}}
	if _, err := resolver.ResolveCgroupID(context.Background(), "pod"); err == nil {
		t.Fatal("expected invalid PID error")
	}
}

func TestRuntimeCgroupResolverRequiresRuntime(t *testing.T) {
	if _, err := (RuntimeCgroupResolver{}).ResolveCgroupID(context.Background(), "pod"); err == nil {
		t.Fatal("expected missing runtime error")
	}
}
