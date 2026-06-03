package config

import (
	"flag"
	"fmt"
	"time"
)

const DefaultHintTTL = 2 * time.Millisecond

type BenchmarkConfig struct {
	Interface string
	MapDir    string
	Namespace string
	PodName   string
	HintTTL   time.Duration
	DryRun    bool
}

func DefaultBenchmarkConfig() BenchmarkConfig {
	return BenchmarkConfig{MapDir: "/sys/fs/bpf/kernel-relay", Namespace: "kernel-relay", HintTTL: DefaultHintTTL}
}

func ParseBenchmarkArgs(args []string) (BenchmarkConfig, string, error) {
	cfg := DefaultBenchmarkConfig()
	if len(args) == 0 {
		return cfg, "help", nil
	}
	command := args[0]
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.StringVar(&cfg.Interface, "interface", "", "interface for generic XDP attachment")
	fs.StringVar(&cfg.MapDir, "map-dir", cfg.MapDir, "bpffs directory for shared maps")
	fs.StringVar(&cfg.Namespace, "namespace", cfg.Namespace, "Kubernetes namespace")
	fs.StringVar(&cfg.PodName, "pod", "kernel-relay-fixture", "fixture Pod name")
	fs.DurationVar(&cfg.HintTTL, "hint-ttl", cfg.HintTTL, "maximum hint age")
	fs.BoolVar(&cfg.DryRun, "dry-run", false, "do not mutate external state")
	if err := fs.Parse(args[1:]); err != nil {
		return cfg, command, err
	}
	if cfg.HintTTL <= 0 {
		return cfg, command, fmt.Errorf("hint-ttl must be positive")
	}
	return cfg, command, nil
}
