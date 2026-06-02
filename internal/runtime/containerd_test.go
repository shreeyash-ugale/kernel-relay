package runtime

import (
	"context"
	"fmt"
	"testing"
)

func TestContainerPIDParsesContainerdInspectInfo(t *testing.T) {
	pid, err := containerPID([]byte(`{"info":{"pid":12345}}`))
	if err != nil || pid != 12345 {
		t.Fatalf("pid=%d err=%v", pid, err)
	}
}

func TestContainerPIDRejectsMissingPID(t *testing.T) {
	if _, err := containerPID([]byte(`{"info":{}}`)); err == nil {
		t.Fatal("expected missing PID error")
	}
}

func TestClientResolvePodPIDUsesPodLabel(t *testing.T) {
	client := ContainerdClient{Executor: &sequenceRunner{outputs: [][]byte{
		[]byte(`{"containers":[{"id":"abc"}]}`),
		[]byte(`{"info":{"pid":12345}}`),
	}}}
	pid, err := client.ResolveContainerPID(context.Background(), "pod-uid")
	if err != nil || pid != 12345 {
		t.Fatalf("pid=%d err=%v", pid, err)
	}
}

type sequenceRunner struct {
	outputs [][]byte
	index   int
}

func (r *sequenceRunner) Run(_ context.Context, _ string, _ ...string) ([]byte, error) {
	if r.index >= len(r.outputs) {
		return nil, fmt.Errorf("unexpected command")
	}
	out := r.outputs[r.index]
	r.index++
	return out, nil
}
