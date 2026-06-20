package bpf

import (
	"context"
	"fmt"
	"os/exec"
)

type CommandExecutor interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type OSCommandExecutor struct{}

func (OSCommandExecutor) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

// PinnedPodIPMap updates the pinned workload maps through bpftool:
// pod_ip_to_workload (XDP's destination filter) and leaf_cgroup_to_workload
// (the acceptor's and scheduler's workload task set).
type PinnedPodIPMap struct {
	Root     string
	Executor CommandExecutor
}

const (
	podIPMap      = "pod_ip_to_workload"
	leafCgroupMap = "leaf_cgroup_to_workload"
)

func (m PinnedPodIPMap) PutPodIP(key uint32, workload uint64) error {
	return m.run("update", podIPMap, bytes32(key), bytes64(workload))
}

func (m PinnedPodIPMap) DeletePodIP(key uint32) error {
	return m.run("delete", podIPMap, bytes32(key), nil)
}

func (m PinnedPodIPMap) PutLeafCgroup(cgroupID, workload uint64) error {
	return m.run("update", leafCgroupMap, bytes64(cgroupID), bytes64(workload))
}

func (m PinnedPodIPMap) DeleteLeafCgroup(cgroupID uint64) error {
	return m.run("delete", leafCgroupMap, bytes64(cgroupID), nil)
}

func (m PinnedPodIPMap) run(operation, name string, key, value []string) error {
	runner := m.Executor
	if runner == nil {
		runner = OSCommandExecutor{}
	}
	args := append([]string{"map", operation, "pinned", m.Root + "/" + name, "key", "hex"}, key...)
	if value != nil {
		args = append(append(args, "value", "hex"), value...)
	}
	_, err := runner.Run(context.Background(), "bpftool", args...)
	return err
}

func bytes32(value uint32) []string { return leBytes(uint64(value), 4) }
func bytes64(value uint64) []string { return leBytes(value, 8) }

func leBytes(value uint64, width int) []string {
	out := make([]string, width)
	for i := range out {
		out[i] = fmt.Sprintf("%02x", byte(value>>(8*i)))
	}
	return out
}
