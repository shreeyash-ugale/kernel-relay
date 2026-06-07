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

type AttachmentConfig struct {
	MapRoot, XDPObject, AcceptorObject, ConsumerObject, LoaderPath string
	Interfaces                                     []string
}
type AttachmentManager struct {
	Executor CommandExecutor
	State    func() string
	process  Process
	attached []string
	sockOps  []string
	sockOpsProgram string
}

func (m *AttachmentManager) Start(ctx context.Context, cfg AttachmentConfig) error {
	if m.Executor == nil || m.State == nil {
		return fmt.Errorf("host command executor and scheduler state reader are required")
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
		if _, err := m.Executor.Run(ctx, "bpftool", "net", "attach", "xdpgeneric", "pinned", cfg.MapRoot+"/xdp/xdp_informant", "dev", device); err != nil {
			_ = m.Stop(ctx)
			return fmt.Errorf("attach XDP to %s: %w", device, err)
		}
		m.attached = append(m.attached, device)
	}
	return nil
}

func (m *AttachmentManager) Stop(ctx context.Context) error {
	var first error
	for i := len(m.sockOps) - 1; i >= 0; i-- {
		if err := m.DetachSockOps(ctx, m.sockOps[i]); err != nil && first == nil {
			first = err
		}
	}
	for i := len(m.attached) - 1; i >= 0; i-- {
		if _, err := m.Executor.Run(ctx, "bpftool", "net", "detach", "xdpgeneric", "dev", m.attached[i]); err != nil && first == nil {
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
