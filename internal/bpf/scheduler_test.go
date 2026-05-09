package bpf

import (
	"context"
	"testing"
)

func TestSchedulerRequiresArtifacts(t *testing.T) {
	if _, err := (Scheduler{}).Start(context.Background()); err == nil {
		t.Fatal("expected missing artifact error")
	}
}
