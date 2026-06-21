// Package host runs host commands and long-lived helper processes, such as
// the Stage 2 scheduler loader.
package host

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
)

// Process is a started helper that can be stopped.
type Process interface{ Stop(context.Context) error }

// CommandExecutor runs short commands and starts long-lived ones.
type CommandExecutor interface {
	Run(context.Context, string, ...string) ([]byte, error)
	Start(context.Context, string, ...string) (Process, error)
}

type OSCommandExecutor struct{}

func (OSCommandExecutor) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

func (OSCommandExecutor) Start(_ context.Context, name string, args ...string) (Process, error) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return commandProcess{cmd: cmd}, nil
}

type commandProcess struct{ cmd *exec.Cmd }

// Stop sends SIGINT and waits; it kills the process if ctx ends first.
func (p commandProcess) Stop(ctx context.Context) error {
	if p.cmd.Process == nil {
		return nil
	}
	if err := p.cmd.Process.Signal(syscall.SIGINT); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- p.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		_ = p.cmd.Process.Kill()
		return ctx.Err()
	}
}
