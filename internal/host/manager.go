package host

import (
	"context"
	"fmt"
	"time"
)

type Process interface { Stop(context.Context) error }
type Runner interface {
	Run(context.Context, string, ...string) ([]byte, error)
	Start(context.Context, string, ...string) (Process, error)
}

type Config struct { MapRoot, XDPObject, ConsumerObject, LoaderPath string; Interfaces []string }
type Manager struct { Runner Runner; State func() string; process Process; attached []string }

func (m *Manager) Start(ctx context.Context, cfg Config) error {
	if m.Runner == nil || m.State == nil { return fmt.Errorf("host runner and scheduler state reader are required") }
	if _, err := m.Runner.Run(ctx, "bpftool", "prog", "loadall", cfg.XDPObject, cfg.MapRoot+"/xdp", "pinmaps", cfg.MapRoot); err != nil { return fmt.Errorf("load XDP: %w", err) }
	p, err := m.Runner.Start(ctx, cfg.LoaderPath, cfg.ConsumerObject, cfg.MapRoot)
	if err != nil { return fmt.Errorf("start sched_ext loader: %w", err) }
	m.process = p
	deadline := time.Now().Add(5 * time.Second)
	for m.State() != "enabled" && time.Now().Before(deadline) { time.Sleep(50 * time.Millisecond) }
	if m.State() != "enabled" { _ = p.Stop(ctx); return fmt.Errorf("sched_ext did not enable") }
	for _, device := range cfg.Interfaces {
		if _, err := m.Runner.Run(ctx, "bpftool", "net", "attach", "xdpgeneric", "pinned", cfg.MapRoot+"/xdp/xdp_informant", "dev", device); err != nil { _ = m.Stop(ctx); return fmt.Errorf("attach XDP to %s: %w", device, err) }
		m.attached = append(m.attached, device)
	}
	return nil
}

func (m *Manager) Stop(ctx context.Context) error {
	var first error
	for i := len(m.attached)-1; i >= 0; i-- { if _, err := m.Runner.Run(ctx, "bpftool", "net", "detach", "xdpgeneric", "dev", m.attached[i]); err != nil && first == nil { first = err } }
	m.attached = nil
	if m.process != nil { if err := m.process.Stop(ctx); err != nil && first == nil { first = err }; m.process = nil }
	return first
}
