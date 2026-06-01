package config

import (
	"strings"
	"testing"
)

func TestLoadServiceConfigAppliesDefaults(t *testing.T) {
	cfg, err := Load(strings.NewReader("nodeName: worker-a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NodeName != "worker-a" || cfg.MetricsAddress != "127.0.0.1:9464" || cfg.CPUUtilizationThreshold != 80 {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestServiceConfigRejectsUnsafeMapRoot(t *testing.T) {
	_, err := Load(strings.NewReader("nodeName: worker-a\nmapRoot: /tmp/maps\n"))
	if err == nil || !strings.Contains(err.Error(), "mapRoot") {
		t.Fatalf("expected mapRoot error, got %v", err)
	}
}
