package config

import (
	"fmt"
	"io"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultMapRoot        = "/sys/fs/bpf/kernel-relay"
	DefaultCRIEndpoint    = "unix:///run/containerd/containerd.sock"
	DefaultKubeconfig     = "/etc/kubernetes/kubelet.conf"
	DefaultMetricsAddress = "127.0.0.1:9464"
	DefaultReportDir      = "/var/lib/kernel-relay/reports"
	DefaultAssetDir       = "/usr/local/lib/kernel-relay"
)

// DaemonConfig defines the node-local daemon contract.
type DaemonConfig struct {
	NodeName                string        `yaml:"nodeName"`
	XDPInterfaces           []string      `yaml:"xdpInterfaces"`
	CRIEndpoint             string        `yaml:"criEndpoint"`
	Kubeconfig              string        `yaml:"kubeconfig"`
	MapRoot                 string        `yaml:"mapRoot"`
	MetricsAddress          string        `yaml:"metricsAddress"`
	ReportDir               string        `yaml:"reportDir"`
	AssetDir                string        `yaml:"assetDir"`
	HintTTL                 time.Duration `yaml:"hintTTL"`
	CPUUtilizationThreshold int           `yaml:"cpuUtilizationThreshold"`
	ConnectionAware         bool          `yaml:"connectionAware"`
}

func DefaultDaemonConfig() DaemonConfig {
	return DaemonConfig{
		CRIEndpoint:             DefaultCRIEndpoint,
		Kubeconfig:              DefaultKubeconfig,
		MapRoot:                 DefaultMapRoot,
		MetricsAddress:          DefaultMetricsAddress,
		ReportDir:               DefaultReportDir,
		AssetDir:                DefaultAssetDir,
		HintTTL:                 DefaultHintTTL,
		CPUUtilizationThreshold: 80,
	}
}

func Load(reader io.Reader) (DaemonConfig, error) {
	cfg := DefaultDaemonConfig()
	if err := yaml.NewDecoder(reader).Decode(&cfg); err != nil {
		return DaemonConfig{}, fmt.Errorf("decode daemon config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return DaemonConfig{}, err
	}
	return cfg, nil
}

func (c DaemonConfig) Validate() error {
	if strings.TrimSpace(c.NodeName) == "" {
		return fmt.Errorf("nodeName is required")
	}
	if len(c.XDPInterfaces) == 0 {
		return fmt.Errorf("xdpInterfaces is required")
	}
	for _, device := range c.XDPInterfaces {
		if strings.TrimSpace(device) == "" {
			return fmt.Errorf("xdpInterfaces must not contain empty values")
		}
	}
	if c.MapRoot != DefaultMapRoot && !strings.HasPrefix(c.MapRoot, DefaultMapRoot+"/") {
		return fmt.Errorf("mapRoot must be within %s", DefaultMapRoot)
	}
	if c.CRIEndpoint == "" || !strings.HasPrefix(c.CRIEndpoint, "unix://") {
		return fmt.Errorf("criEndpoint must use unix://")
	}
	if strings.TrimSpace(c.Kubeconfig) == "" {
		return fmt.Errorf("kubeconfig is required")
	}
	if c.MetricsAddress == "" {
		return fmt.Errorf("metricsAddress is required")
	}
	if strings.TrimSpace(c.AssetDir) == "" {
		return fmt.Errorf("assetDir is required")
	}
	if c.HintTTL <= 0 {
		return fmt.Errorf("hintTTL must be positive")
	}
	if c.CPUUtilizationThreshold < 1 || c.CPUUtilizationThreshold > 100 {
		return fmt.Errorf("cpuUtilizationThreshold must be between 1 and 100")
	}
	return nil
}
