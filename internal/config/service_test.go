package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadServiceConfigAppliesDefaults(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NodeName != "worker-a" || cfg.MetricsAddress != "127.0.0.1:9464" || cfg.CPUUtilizationThreshold != 80 {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestServiceConfigRejectsUnsafeMapRoot(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nmapRoot: /tmp/maps\n"))
	if err == nil || !strings.Contains(err.Error(), "mapRoot") {
		t.Fatalf("expected mapRoot error, got %v", err)
	}
}

func TestLoadServiceConfigParsesDuration(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nhintTTL: 5ms\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HintTTL != 5*time.Millisecond {
		t.Fatalf("hint TTL=%s", cfg.HintTTL)
	}
}

func TestServiceConfigRequiresKubeconfig(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0]\nkubeconfig: ''\n"))
	if err == nil || !strings.Contains(err.Error(), "kubeconfig") {
		t.Fatalf("expected kubeconfig error, got %v", err)
	}
}

func TestServiceConfigRequiresXDPInterfaces(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\n"))
	if err == nil || !strings.Contains(err.Error(), "xdpInterfaces") {
		t.Fatalf("expected xdpInterfaces error, got %v", err)
	}
}

func TestServiceConfigRejectsBlankXDPInterface(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nxdpInterfaces: [eth0, '']\n"))
	if err == nil || !strings.Contains(err.Error(), "xdpInterfaces") {
		t.Fatalf("expected xdpInterfaces error, got %v", err)
	}
}
