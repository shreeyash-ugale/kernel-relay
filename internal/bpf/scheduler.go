package bpf

import (
	"context"
	"fmt"
	"os/exec"
)

type Scheduler struct {
	Binary string
	Object string
	MapDir string
}

func (s Scheduler) Start(ctx context.Context) (*exec.Cmd, error) {
	if s.Binary == "" || s.Object == "" {
		return nil, fmt.Errorf("scheduler binary and object are required")
	}
	cmd := exec.CommandContext(ctx, s.Binary, s.Object, s.MapDir)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start scheduler: %w", err)
	}
	return cmd, nil
}
