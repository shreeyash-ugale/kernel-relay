package bpf

import (
	"context"
	"fmt"
	"os/exec"
)

type CommandRunner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type OSRunner struct{}

func (OSRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

// PinnedIPv4Map updates the shared XDP-to-sched_ext map through bpftool.
type PinnedIPv4Map struct {
	Root   string
	Runner CommandRunner
}

func (m PinnedIPv4Map) PutIPv4(key uint32, cgroupID uint64) error {
	return m.update(context.Background(), "update", key, cgroupID)
}

func (m PinnedIPv4Map) DeleteIPv4(key uint32) error {
	runner := m.Runner
	if runner == nil {
		runner = OSRunner{}
	}
	args := []string{"map", "delete", "pinned", m.path(), "key", "hex"}
	args = append(args, bytes32(key)...)
	_, err := runner.Run(context.Background(), "bpftool", args...)
	return err
}

func (m PinnedIPv4Map) update(ctx context.Context, operation string, key uint32, cgroupID uint64) error {
	runner := m.Runner
	if runner == nil {
		runner = OSRunner{}
	}
	args := []string{"map", operation, "pinned", m.path(), "key", "hex"}
	args = append(args, bytes32(key)...)
	args = append(args, "value", "hex")
	args = append(args, bytes64(cgroupID)...)
	_, err := runner.Run(ctx, "bpftool", args...)
	return err
}

func (m PinnedIPv4Map) path() string { return m.Root + "/pod_ip_to_workload" }
func bytes32(value uint32) []string {
	return []string{fmt.Sprintf("%02x", byte(value)), fmt.Sprintf("%02x", byte(value>>8)), fmt.Sprintf("%02x", byte(value>>16)), fmt.Sprintf("%02x", byte(value>>24))}
}
func bytes64(value uint64) []string {
	return []string{fmt.Sprintf("%02x", byte(value)), fmt.Sprintf("%02x", byte(value>>8)), fmt.Sprintf("%02x", byte(value>>16)), fmt.Sprintf("%02x", byte(value>>24)), fmt.Sprintf("%02x", byte(value>>32)), fmt.Sprintf("%02x", byte(value>>40)), fmt.Sprintf("%02x", byte(value>>48)), fmt.Sprintf("%02x", byte(value>>56))}
}
