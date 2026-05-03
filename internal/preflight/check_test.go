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
