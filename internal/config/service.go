package config

import (
	"fmt"
	"io"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultMapRoot        = "/sys/fs/bpf/scx-direct"
	DefaultCRIEndpoint    = "unix:///run/containerd/containerd.sock"
	DefaultKubeconfig      = "/etc/kubernetes/kubelet.conf"
	DefaultMetricsAddress = "127.0.0.1:9464"
	DefaultReportDir      = "/var/lib/scx-direct/reports"
)

// ServiceConfig defines the node-local daemon contract.
type ServiceConfig struct {
	NodeName                string        `yaml:"nodeName"`
	CRIEndpoint             string        `yaml:"criEndpoint"`
	Kubeconfig              string        `yaml:"kubeconfig"`
	MapRoot                 string        `yaml:"mapRoot"`
	MetricsAddress          string        `yaml:"metricsAddress"`
	ReportDir               string        `yaml:"reportDir"`
	HintTTL                 time.Duration `yaml:"hintTTL"`
	CPUUtilizationThreshold int           `yaml:"cpuUtilizationThreshold"`
}

func DefaultService() ServiceConfig {
	return ServiceConfig{
		CRIEndpoint:             DefaultCRIEndpoint,
		Kubeconfig:              DefaultKubeconfig,
		MapRoot:                 DefaultMapRoot,
		MetricsAddress:          DefaultMetricsAddress,
		ReportDir:               DefaultReportDir,
		HintTTL:                 DefaultHintTTL,
		CPUUtilizationThreshold: 80,
	}
}

func Load(reader io.Reader) (ServiceConfig, error) {
	cfg := DefaultService()
	if err := yaml.NewDecoder(reader).Decode(&cfg); err != nil {
		return ServiceConfig{}, fmt.Errorf("decode service config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return ServiceConfig{}, err
	}
	return cfg, nil
}

func (c ServiceConfig) Validate() error {
	if strings.TrimSpace(c.NodeName) == "" {
		return fmt.Errorf("nodeName is required")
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
	if c.HintTTL <= 0 {
		return fmt.Errorf("hintTTL must be positive")
	}
	if c.CPUUtilizationThreshold < 1 || c.CPUUtilizationThreshold > 100 {
		return fmt.Errorf("cpuUtilizationThreshold must be between 1 and 100")
	}
	return nil
}
