package k8s

import (
	"context"
	"testing"
)

type fakeRunner struct {
	out []byte
	err error
}

func (f fakeRunner) Run(context.Context, string, ...string) ([]byte, error) { return f.out, f.err }

func TestGetPodParsesIdentity(t *testing.T) {
	c := KubectlClient{Executor: fakeRunner{out: []byte(`{"metadata":{"name":"fixture","namespace":"kernel-relay","uid":"abc"},"status":{"podIP":"10.42.0.7","phase":"Running"}}`)}}
	pod, err := c.GetPod(context.Background(), "kernel-relay", "fixture")
	if err != nil || pod.UID != "abc" || pod.IP.String() != "10.42.0.7" {
		t.Fatalf("unexpected Pod: %#v, %v", pod, err)
	}
}
