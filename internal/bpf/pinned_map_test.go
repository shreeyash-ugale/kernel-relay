package bpf

import (
	"context"
	"strings"
	"testing"
)

type recordingRunner struct{ args []string }

func (r *recordingRunner) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	r.args = args
	return nil, nil
}

func TestPinnedIPv4MapWritesNetworkKeyAndWorkloadValue(t *testing.T) {
	runner := &recordingRunner{}
	maps := PinnedPodIPMap{Root: "/sys/fs/bpf/kernel-relay", Executor: runner}
	if err := maps.PutPodIP(0x07002a0a, 42); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(runner.args, " ")
	for _, want := range []string{"map update pinned /sys/fs/bpf/kernel-relay/pod_ip_to_workload", "key hex 0a 2a 00 07", "value hex 2a 00 00 00 00 00 00 00"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %s", want, joined)
		}
	}
}
