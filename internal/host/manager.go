package host

import (
	"context"
	"fmt"
	"time"
)

type Process interface{ Stop(context.Context) error }
type CommandExecutor interface {
	Run(context.Context, string, ...string) ([]byte, error)
	Start(context.Context, string, ...string) (Process, error)
}

// XDP attach modes accepted by AttachmentConfig.XDPMode.
const (
	XDPModeGeneric = "generic"
	XDPModeNative  = "native"
)

// Scheduler flags; they mirror KERNEL_RELAY_FLAG_* in bpf/kernel_relay.h.
const (
	FlagEvents   uint32 = 1 << 0
	FlagIdleHint uint32 = 1 << 1
)

// CPUPolicy is one cpu_policy map entry seeded at startup.
type CPUPolicy struct {
	ID       int
	NUMANode int
	Online   bool
}

type AttachmentConfig struct {
	MapRoot, XDPObject, AcceptorObject, ConsumerObject, LoaderPath string
	Interfaces                                                     []string
	// XDPMode is XDPModeGeneric (default) or XDPModeNative.
	XDPMode string
	// HintTTL, UtilizationThreshold, and Flags populate scheduler_config.
	// Zero values keep the BPF defaults.
	HintTTL              time.Duration
	UtilizationThreshold int
	Flags                uint32
	// CPUs seeds cpu_policy so the sticky policy can validate hinted CPUs.
	CPUs []CPUPolicy
}

type AttachmentManager struct {
	Executor       CommandExecutor
	State          func() string
	process        Process
	attached       []attachment
	sockOps        []string
	sockOpsProgram string
}

type attachment struct{ device, mode string }

func bpftoolMode(mode string) (string, error) {
	switch mode {
	case "", XDPModeGeneric:
		return "xdpgeneric", nil
	case XDPModeNative:
		return "xdpdrv", nil
	default:
		return "", fmt.Errorf("unsupported XDP mode %q", mode)
	}
}

func (m *AttachmentManager) Start(ctx context.Context, cfg AttachmentConfig) error {
	if m.Executor == nil || m.State == nil {
		return fmt.Errorf("host command executor and scheduler state reader are required")
	}
	mode, err := bpftoolMode(cfg.XDPMode)
	if err != nil {
		return err
	}
	if _, err := m.Executor.Run(ctx, "bpftool", "prog", "loadall", cfg.XDPObject, cfg.MapRoot+"/xdp", "pinmaps", cfg.MapRoot); err != nil {
		return fmt.Errorf("load XDP: %w", err)
	}
	if cfg.AcceptorObject != "" {
		if _, err := m.Executor.Run(ctx, "bpftool", "prog", "loadall", cfg.AcceptorObject, cfg.MapRoot+"/acceptor",
			"map", "name", "leaf_cgroup_to_workload", "pinned", cfg.MapRoot+"/leaf_cgroup_to_workload",
			"map", "name", "flow_to_worker", "pinned", cfg.MapRoot+"/flow_to_worker", "autoattach"); err != nil {
			return fmt.Errorf("load TCP acceptor: %w", err)
		}
	}
	if err := m.seedMaps(ctx, cfg); err != nil {
		return err
	}
	p, err := m.Executor.Start(ctx, cfg.LoaderPath, cfg.ConsumerObject, cfg.MapRoot)
	if err != nil {
		return fmt.Errorf("start sched_ext loader: %w", err)
	}
	m.process = p
	deadline := time.Now().Add(5 * time.Second)
	for m.State() != "enabled" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if m.State() != "enabled" {
		_ = p.Stop(ctx)
		return fmt.Errorf("sched_ext did not enable")
	}
	for _, device := range cfg.Interfaces {
		if _, err := m.Executor.Run(ctx, "bpftool", "net", "attach", mode, "pinned", cfg.MapRoot+"/xdp/xdp_informant", "dev", device); err != nil {
			_ = m.Stop(ctx)
			return fmt.Errorf("attach XDP (%s) to %s: %w", cfg.XDPMode, device, err)
		}
		m.attached = append(m.attached, attachment{device: device, mode: mode})
	}
	return nil
}

// seedMaps writes scheduler_config and cpu_policy before the scheduler
// starts, so configured values take effect on the first wakeup.
func (m *AttachmentManager) seedMaps(ctx context.Context, cfg AttachmentConfig) error {
	if cfg.HintTTL < 0 || cfg.UtilizationThreshold < 0 || cfg.UtilizationThreshold > 100 {
		return fmt.Errorf("invalid scheduler configuration")
	}
	value := append(append(leBytes(uint64(cfg.UtilizationThreshold), 4), leBytes(uint64(cfg.Flags), 4)...),
		leBytes(uint64(cfg.HintTTL.Nanoseconds()), 8)...)
	args := append([]string{"map", "update", "pinned", cfg.MapRoot + "/scheduler_config", "key", "hex"}, leBytes(0, 4)...)
	args = append(append(args, "value", "hex"), value...)
	if _, err := m.Executor.Run(ctx, "bpftool", args...); err != nil {
		return fmt.Errorf("write scheduler_config: %w", err)
	}
	for _, cpu := range cfg.CPUs {
		online := uint64(0)
		if cpu.Online {
			online = 1
		}
		value := append(append(append(leBytes(uint64(cpu.NUMANode), 4), leBytes(0, 4)...), leBytes(online, 4)...), leBytes(0, 4)...)
		args := append([]string{"map", "update", "pinned", cfg.MapRoot + "/cpu_policy", "key", "hex"}, leBytes(uint64(cpu.ID), 4)...)
		args = append(append(args, "value", "hex"), value...)
		if _, err := m.Executor.Run(ctx, "bpftool", args...); err != nil {
			return fmt.Errorf("write cpu_policy for CPU %d: %w", cpu.ID, err)
		}
	}
	return nil
}

func leBytes(value uint64, width int) []string {
	out := make([]string, width)
	for i := range out {
		out[i] = fmt.Sprintf("%02x", byte(value>>(8*i)))
	}
	return out
}

func (m *AttachmentManager) Stop(ctx context.Context) error {
	var first error
	for i := len(m.sockOps) - 1; i >= 0; i-- {
		if err := m.DetachSockOps(ctx, m.sockOps[i]); err != nil && first == nil {
			first = err
		}
	}
	for i := len(m.attached) - 1; i >= 0; i-- {
		if _, err := m.Executor.Run(ctx, "bpftool", "net", "detach", m.attached[i].mode, "dev", m.attached[i].device); err != nil && first == nil {
			first = err
		}
	}
	m.attached = nil
	if m.process != nil {
		if err := m.process.Stop(ctx); err != nil && first == nil {
			first = err
		}
		m.process = nil
	}
	return first
}

func (m *AttachmentManager) AttachSockOps(ctx context.Context, programPath, cgroupPath string) error {
	if m.Executor == nil {
		return fmt.Errorf("host command executor is required")
	}
	if _, err := m.Executor.Run(ctx, "bpftool", "cgroup", "attach", cgroupPath, "cgroup_sock_ops", "pinned", programPath); err != nil {
		return fmt.Errorf("attach sock_ops to %s: %w", cgroupPath, err)
	}
	m.sockOps = append(m.sockOps, cgroupPath)
	m.sockOpsProgram = programPath
	return nil
}

func (m *AttachmentManager) DetachSockOps(ctx context.Context, cgroupPath string) error {
	if m.Executor == nil {
		return fmt.Errorf("host command executor is required")
	}
	_, err := m.Executor.Run(ctx, "bpftool", "cgroup", "detach", cgroupPath, "cgroup_sock_ops", "pinned", m.sockOpsProgram)
	return err
}
