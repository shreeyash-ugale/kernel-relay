package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDaemonConfigAppliesDefaults(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NodeName != "worker-a" || cfg.MetricsAddress != "127.0.0.1:9464" || cfg.CPUUtilizationThreshold != 80 {
		t.Fatalf("unexpected config: %#v", cfg)
	}
	if cfg.ConnectionAware {
		t.Fatal("connection-aware scheduling must default to disabled")
	}
}

func TestLoadDaemonConfigEnablesConnectionAwareMode(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nconnectionAware: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ConnectionAware {
		t.Fatal("connection-aware scheduling was not enabled")
	}
}

func TestLoadDaemonConfigDefaultsAndValidatesXDPModeAndPolicy(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.XDPMode != "generic" || cfg.HintPolicy != HintPolicySticky {
		t.Fatalf("unexpected defaults: mode=%q policy=%q", cfg.XDPMode, cfg.HintPolicy)
	}
	cfg, err = Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nxdpMode: native\nhintPolicy: idle\n"))
	if err != nil || cfg.XDPMode != "native" || cfg.HintPolicy != HintPolicyIdle {
		t.Fatalf("cfg=%#v err=%v", cfg, err)
	}
	for _, bad := range []string{"xdpMode: offload\n", "hintPolicy: random\n"} {
		if _, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\n" + bad)); err == nil {
			t.Fatalf("expected validation error for %q", bad)
		}
	}
}

func TestDaemonConfigRejectsUnsafeMapRoot(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nmapRoot: /tmp/maps\n"))
	if err == nil || !strings.Contains(err.Error(), "mapRoot") {
		t.Fatalf("expected mapRoot error, got %v", err)
	}
}

func TestLoadDaemonConfigParsesDuration(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nhintTTL: 5ms\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HintTTL != 5*time.Millisecond {
		t.Fatalf("hint TTL=%s", cfg.HintTTL)
	}
}

func TestDaemonConfigRequiresKubeconfig(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nkubeconfig: ''\n"))
	if err == nil || !strings.Contains(err.Error(), "kubeconfig") {
		t.Fatalf("expected kubeconfig error, got %v", err)
	}
}

func TestDaemonConfigRequiresXDPInterfaces(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\n"))
	if err == nil || !strings.Contains(err.Error(), "xdpInterfaces") {
		t.Fatalf("expected xdpInterfaces error, got %v", err)
	}
}

func TestDaemonConfigRejectsBlankXDPInterface(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0, '']\n"))
	if err == nil || !strings.Contains(err.Error(), "xdpInterfaces") {
		t.Fatalf("expected xdpInterfaces error, got %v", err)
	}
}
