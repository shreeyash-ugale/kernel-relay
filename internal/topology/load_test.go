package topology

import "testing"

func TestUtilizationComputesBusyDelta(t *testing.T) {
	previous, err := ParseCPUStat("cpu0  10 0 10 80 0 0 0 0\n")
	if err != nil {
		t.Fatal(err)
	}
	current, err := ParseCPUStat("cpu0  40 0 20 120 0 0 0 0\n")
	if err != nil {
		t.Fatal(err)
	}
	got := ComputeUtilization(previous, current)
	if got[0] != 50 {
		t.Fatalf("utilization=%v, want cpu0=50", got)
	}
}
