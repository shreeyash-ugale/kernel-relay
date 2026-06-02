package topology

import "testing"

func TestSelectUsesHintWhenBelowThreshold(t *testing.T) {
	selection := SelectCPU(2, []CPU{{ID: 2, NUMANode: 0, Utilization: 40}}, 80, 0)
	if selection.CPU != 2 || selection.Reason != Hint {
		t.Fatalf("unexpected selection: %#v", selection)
	}
}

func TestSelectUsesSameNUMAFallbackWhenHintBusy(t *testing.T) {
	cpus := []CPU{{ID: 2, NUMANode: 0, Utilization: 95}, {ID: 3, NUMANode: 0, Utilization: 10}, {ID: 4, NUMANode: 1, Utilization: 1}}
	selection := SelectCPU(2, cpus, 80, 0)
	if selection.CPU != 3 || selection.Reason != NUMAFallback {
		t.Fatalf("unexpected selection: %#v", selection)
	}
}

func TestSelectUsesDefaultWhenNoSameNUMACandidate(t *testing.T) {
	selection := SelectCPU(2, []CPU{{ID: 2, NUMANode: 0, Utilization: 95}}, 80, 7)
	if selection.CPU != 7 || selection.Reason != DefaultFallback {
		t.Fatalf("unexpected selection: %#v", selection)
	}
}
