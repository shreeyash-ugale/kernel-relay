package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/host"
	"github.com/shreeyash-ugale/kernel-relay/internal/topology"
)

func TestNewRejectsInvalidConfig(t *testing.T) {
	_, err := New(config.DaemonConfig{})
	if err == nil {
		t.Fatal("expected configuration error")
	}
}

func TestAttachmentConfigCarriesSchedulerSettings(t *testing.T) {
	cfg := config.DefaultDaemonConfig()
	cfg.XDPInterfaces = []string{"enp7s0"}
	cfg.XDPMode = "native"
	cfg.HintPolicy = config.HintPolicyIdle
	cfg.HintTTL = 3 * time.Millisecond
	cfg.CPUUtilizationThreshold = 70
	got := attachmentConfig(cfg, []topology.CPU{{ID: 0, Online: true}, {ID: 1, NUMANode: 1}})
	if got.XDPMode != "native" || got.HintTTL != 3*time.Millisecond || got.UtilizationThreshold != 70 {
		t.Fatalf("unexpected attachment config: %#v", got)
	}
	if got.Flags&host.FlagIdleHint == 0 {
		t.Fatal("idle hint policy did not set FlagIdleHint")
	}
	if len(got.CPUs) != 2 || !got.CPUs[0].Online || got.CPUs[1].Online || got.CPUs[1].NUMANode != 1 {
		t.Fatalf("unexpected CPU policies: %#v", got.CPUs)
	}
	if got.AcceptorObject != filepath.Join(cfg.AssetDir, "acceptor.bpf.o") {
		t.Fatalf("acceptor object=%s", got.AcceptorObject)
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
