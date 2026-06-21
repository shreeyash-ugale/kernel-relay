package config

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultMapRoot        = "/sys/fs/bpf/kernel-relay"
	DefaultKubeconfig     = "/etc/kubernetes/kubelet.conf"
	DefaultMetricsAddress = "127.0.0.1:9464"
	DefaultAssetDir       = "/usr/local/lib/kernel-relay"
	DefaultStateDir       = "/var/lib/kernel-relay"
)

// Partition modes.
const (
	ModeCpuset = "cpuset" // Stage 1: IRQ affinity plus cgroup cpusets
	ModeSched  = "sched"  // Stage 2: IRQ affinity plus the sched_ext partition scheduler
)

// Meter sources.
const (
	MeterAuto = "auto"
	MeterBPF  = "bpf"
	MeterProc = "proc"
)

// MaxMeterIRQCost bounds meterIRQCost: the CPU time each NIC interrupt costs
// outside the handler, which the kernel cannot see (interrupt delivery in a VM).
const MaxMeterIRQCost = 20 * time.Microsecond

// Policies for Pods that did not opt in.
const (
	OthersShare   = "share"   // leave them alone
	OthersConfine = "confine" // keep them on the IRQ CPUs plus SharedCPUs
)

// DaemonConfig is the node agent's configuration.
type DaemonConfig struct {
	NodeName       string        `yaml:"nodeName"`
	Kubeconfig     string        `yaml:"kubeconfig"`
	Mode           string        `yaml:"mode"`
	NICs           []NICConfig   `yaml:"nics"`
	Sizer          SizerConfig   `yaml:"sizer"`
	Others         OthersConfig  `yaml:"others"`
	Sched          SchedConfig   `yaml:"sched"`
	Meter          string        `yaml:"meter"`
	MeterIRQCost   time.Duration `yaml:"meterIRQCost"`
	Tick           time.Duration `yaml:"tick"`
	MapRoot        string        `yaml:"mapRoot"`
	AssetDir       string        `yaml:"assetDir"`
	StateDir       string        `yaml:"stateDir"`
	MetricsAddress string        `yaml:"metricsAddress"`
}

// NICConfig names one NIC whose queue interrupts the agent places.
type NICConfig struct {
	Name string `yaml:"name"`
	// QueuePattern overrides the regular expression that picks queue IRQs
	// out of /proc/interrupts labels.
	QueuePattern string `yaml:"queuePattern"`
	// IRQs, when set, replaces discovery.
	IRQs []int `yaml:"irqs"`
}

// SizerConfig sets how the IRQ CPU set follows the measured load.
type SizerConfig struct {
	TargetUtil    float64       `yaml:"targetUtil"`
	GrowAbove     float64       `yaml:"growAbove"`
	GrowAfter     time.Duration `yaml:"growAfter"`
	ShrinkMargin  float64       `yaml:"shrinkMargin"`
	ShrinkAfter   time.Duration `yaml:"shrinkAfter"`
	MinDwell      time.Duration `yaml:"minDwell"`
	MoveImbalance float64       `yaml:"moveImbalance"`
	MinNet        int           `yaml:"minNet"`
	// MaxNet of 0 means the number of queues.
	MaxNet int `yaml:"maxNet"`
}

// OthersConfig sets what happens to Pods that did not opt in.
type OthersConfig struct {
	Policy     string `yaml:"policy"`
	SharedCPUs int    `yaml:"sharedCPUs"`
}

// SchedConfig tunes the Stage 2 scheduler.
type SchedConfig struct {
	SpillToNet bool `yaml:"spillToNet"`
	SliceUs    int  `yaml:"sliceUs"`
}

func DefaultDaemonConfig() DaemonConfig {
	return DaemonConfig{
		Kubeconfig: DefaultKubeconfig,
		Mode:       ModeCpuset,
		Sizer: SizerConfig{
			TargetUtil:    0.85,
			GrowAbove:     0.90,
			GrowAfter:     2 * time.Second,
			ShrinkMargin:  0.15,
			ShrinkAfter:   30 * time.Second,
			MinDwell:      10 * time.Second,
			MoveImbalance: 0.20,
			MinNet:        1,
		},
		Others:         OthersConfig{Policy: OthersShare},
		Sched:          SchedConfig{SliceUs: 5000},
		Meter:          MeterAuto,
		Tick:           time.Second,
		MapRoot:        DefaultMapRoot,
		AssetDir:       DefaultAssetDir,
		StateDir:       DefaultStateDir,
		MetricsAddress: DefaultMetricsAddress,
	}
}

func Load(reader io.Reader) (DaemonConfig, error) {
	cfg := DefaultDaemonConfig()
	decoder := yaml.NewDecoder(reader)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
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
	if strings.TrimSpace(c.Kubeconfig) == "" {
		return fmt.Errorf("kubeconfig is required")
	}
	if c.Mode != ModeCpuset && c.Mode != ModeSched {
		return fmt.Errorf("mode must be %s or %s", ModeCpuset, ModeSched)
	}
	if len(c.NICs) == 0 {
		return fmt.Errorf("nics is required")
	}
	for _, nic := range c.NICs {
		if strings.TrimSpace(nic.Name) == "" {
			return fmt.Errorf("nics entries need a name")
		}
		if nic.QueuePattern != "" {
			if _, err := regexp.Compile(nic.QueuePattern); err != nil {
				return fmt.Errorf("nic %s queuePattern: %w", nic.Name, err)
			}
		}
		for _, irq := range nic.IRQs {
			if irq < 0 || irq >= 1024 {
				return fmt.Errorf("nic %s irq %d out of range 0-1023", nic.Name, irq)
			}
		}
	}
	if err := c.Sizer.validate(c.Tick); err != nil {
		return err
	}
	if c.Others.Policy != OthersShare && c.Others.Policy != OthersConfine {
		return fmt.Errorf("others.policy must be %s or %s", OthersShare, OthersConfine)
	}
	if c.Others.SharedCPUs < 0 {
		return fmt.Errorf("others.sharedCPUs must not be negative")
	}
	if c.Sched.SliceUs <= 0 {
		return fmt.Errorf("sched.sliceUs must be positive")
	}
	if c.Meter != MeterAuto && c.Meter != MeterBPF && c.Meter != MeterProc {
		return fmt.Errorf("meter must be %s, %s or %s", MeterAuto, MeterBPF, MeterProc)
	}
	if c.MeterIRQCost < 0 || c.MeterIRQCost > MaxMeterIRQCost {
		return fmt.Errorf("meterIRQCost must be between 0 and %s", MaxMeterIRQCost)
	}
	if c.Tick <= 0 {
		return fmt.Errorf("tick must be positive")
	}
	if c.MapRoot != DefaultMapRoot && !strings.HasPrefix(c.MapRoot, DefaultMapRoot+"/") {
		return fmt.Errorf("mapRoot must be within %s", DefaultMapRoot)
	}
	if strings.TrimSpace(c.AssetDir) == "" || strings.TrimSpace(c.StateDir) == "" {
		return fmt.Errorf("assetDir and stateDir are required")
	}
	if c.MetricsAddress == "" {
		return fmt.Errorf("metricsAddress is required")
	}
	return nil
}

func (s SizerConfig) validate(tick time.Duration) error {
	switch {
	case s.TargetUtil < 0.3 || s.TargetUtil > 0.95:
		return fmt.Errorf("sizer.targetUtil must be between 0.3 and 0.95")
	case s.GrowAbove <= s.TargetUtil || s.GrowAbove > 1:
		return fmt.Errorf("sizer.growAbove must be above targetUtil and at most 1")
	case s.ShrinkMargin <= 0 || s.ShrinkMargin >= s.TargetUtil:
		return fmt.Errorf("sizer.shrinkMargin must be between 0 and targetUtil")
	case s.MoveImbalance <= 0 || s.MoveImbalance >= 1:
		return fmt.Errorf("sizer.moveImbalance must be between 0 and 1")
	case s.GrowAfter <= 0 || s.ShrinkAfter <= 0:
		return fmt.Errorf("sizer.growAfter and sizer.shrinkAfter must be positive")
	case s.MinDwell < tick:
		return fmt.Errorf("sizer.minDwell must be at least one tick")
	case s.MinNet < 1:
		return fmt.Errorf("sizer.minNet must be at least 1")
	case s.MaxNet != 0 && s.MaxNet < s.MinNet:
		return fmt.Errorf("sizer.maxNet must be 0 or at least minNet")
	}
	return nil
}
