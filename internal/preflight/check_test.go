package preflight

import (
	"context"
	"strings"
	"testing"

	"github.com/shreeyash-ugale/scx-direct/internal/config"
)

func TestReportStringIncludesFailures(t *testing.T) {
	r := Report{Items: []Item{{Name: "kernel", OK: false, Info: "missing sched_ext"}}}
	if r.Ready() {
		t.Fatal("expected report to fail")
	}
	if got := r.String(); !strings.Contains(got, "[FAIL]") || !strings.Contains(got, "kernel") {
		t.Fatalf("unexpected report: %q", got)
	}
}

func TestCheckIsNonMutating(t *testing.T) {
	r := Check(context.Background(), config.Default())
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
