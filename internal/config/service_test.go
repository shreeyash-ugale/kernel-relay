package config

import (
	"strings"
	"testing"
	"time"
)

const minimal = "nodeName: worker-a\nnics: [{name: enp7s0}]\n"

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, err := Load(strings.NewReader(minimal))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != ModeCpuset || cfg.Meter != MeterAuto || cfg.Tick != time.Second {
		t.Fatalf("unexpected defaults: %#v", cfg)
	}
	if cfg.Sizer.TargetUtil != 0.85 || cfg.Sizer.MinDwell != 10*time.Second || cfg.Others.Policy != OthersShare {
		t.Fatalf("unexpected sizer/others defaults: %#v %#v", cfg.Sizer, cfg.Others)
	}
	if cfg.NICs[0].Name != "enp7s0" || cfg.MetricsAddress != DefaultMetricsAddress {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadReadsNestedSettings(t *testing.T) {
	cfg, err := Load(strings.NewReader(minimal + "mode: sched\nsizer: {targetUtil: 0.7, growAbove: 0.8}\nothers: {policy: confine, sharedCPUs: 2}\nsched: {spillToNet: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != ModeSched || cfg.Sizer.TargetUtil != 0.7 || cfg.Sizer.GrowAbove != 0.8 || cfg.Sizer.MinDwell != 10*time.Second {
		t.Fatalf("unexpected sizer: %#v", cfg.Sizer)
	}
	if cfg.Others.Policy != OthersConfine || cfg.Others.SharedCPUs != 2 || !cfg.Sched.SpillToNet || cfg.Sched.SliceUs != 5000 {
		t.Fatalf("unexpected others/sched: %#v %#v", cfg.Others, cfg.Sched)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	for _, bad := range []string{
		"nodeName: worker-a\n",                                     // no NICs
		minimal + "mode: xdp\n",                                    // unknown mode
		minimal + "meter: mpstat\n",                                // unknown meter
		minimal + "sizer: {targetUtil: 0.99}\n",                    // target too high
		minimal + "sizer: {targetUtil: 0.8, growAbove: 0.8}\n",     // grow threshold not above target
		minimal + "sizer: {minDwell: 100ms}\n",                     // dwell shorter than a tick
		minimal + "others: {policy: evict}\n",                      // unknown policy
		minimal + "mapRoot: /tmp/maps\n",                           // outside bpffs root
		"nodeName: worker-a\nnics: [{name: eth0, irqs: [5000]}]\n", // IRQ out of range
		"nodeName: worker-a\nnics: [{name: eth0, queuePattern: '('}]\n",
		minimal + "xdpInterfaces: [eth0]\n", // removed field is an error, not silently ignored
	} {
		if _, err := Load(strings.NewReader(bad)); err == nil {
			t.Fatalf("expected validation error for %q", bad)
		}
	}
}

func TestMeterIRQCost(t *testing.T) {
	cfg, err := Load(strings.NewReader(minimal + "meterIRQCost: 2us\n"))
	if err != nil || cfg.MeterIRQCost != 2*time.Microsecond {
		t.Fatalf("got %v, %v", cfg.MeterIRQCost, err)
	}
	for _, bad := range []string{"-1us", "21us"} {
		if _, err := Load(strings.NewReader(minimal + "meterIRQCost: " + bad + "\n")); err == nil {
			t.Errorf("meterIRQCost %s accepted", bad)
		}
	}
}
