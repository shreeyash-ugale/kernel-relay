package daemon

import (
	"context"
	"testing"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

func TestNewRejectsInvalidConfig(t *testing.T) {
	_, err := New(config.DaemonConfig{})
	if err == nil {
		t.Fatal("expected configuration error")
	}
}

func TestRunStopsWhenContextCancelled(t *testing.T) {
	cfg := config.DefaultDaemonConfig()
	cfg.NodeName = "worker-a"
	cfg.XDPInterfaces = []string{"eth0"}
	service, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := service.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
