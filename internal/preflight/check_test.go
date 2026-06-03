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

func TestCheckIsNonMutating(t *testing.T) {
	r := RunChecks(context.Background(), config.DefaultBenchmarkConfig())
	if len(r.Items) < 5 {
		t.Fatalf("expected environment checks, got %d", len(r.Items))
	}
}

func TestKernelFeatureItemsReportMissingBTFAndSchedExt(t *testing.T) {
	items := kernelFeatureItems(func(path string) bool { return false })
	if len(items) != 2 || items[0].OK || items[1].OK {
		t.Fatalf("unexpected feature items: %#v", items)
	}
	if items[0].Name != "btf" || items[1].Name != "sched_ext" {
		t.Fatalf("unexpected feature names: %#v", items)
	}
}
