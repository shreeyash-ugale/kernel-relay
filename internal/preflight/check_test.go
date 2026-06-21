package preflight

import (
	"context"
	"strings"
	"testing"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

func TestReportStringIncludesFailures(t *testing.T) {
	r := CheckReport{Items: []CheckResult{{Name: "kernel", OK: false, Info: "missing sched_ext"}}}
	if r.Passed() {
		t.Fatal("expected report to fail")
	}
	if got := r.String(); !strings.Contains(got, "[FAIL]") || !strings.Contains(got, "kernel") {
		t.Fatalf("unexpected report: %q", got)
	}
}

func TestCheckListsEachNIC(t *testing.T) {
	cfg := config.DefaultDaemonConfig()
	cfg.NICs = []config.NICConfig{{Name: "eth0"}, {Name: "eth1"}}
	r := RunChecks(context.Background(), cfg)
	var nics int
	for _, item := range r.Items {
		if strings.HasPrefix(item.Name, "nic ") {
			nics++
		}
	}
	if nics != 2 {
		t.Fatalf("expected one check per NIC, got %d in %#v", nics, r.Items)
	}
}

func TestSchedExtIsRequiredOnlyInSchedMode(t *testing.T) {
	missing := func(string) bool { return false }
	if items := kernelFeatureItems(config.ModeCpuset, missing); len(items) != 1 || items[0].Name != "btf" || items[0].OK {
		t.Fatalf("cpuset mode items: %#v", items)
	}
	if items := kernelFeatureItems(config.ModeSched, missing); len(items) != 2 || items[1].Name != "sched_ext" {
		t.Fatalf("sched mode items: %#v", items)
	}
}
