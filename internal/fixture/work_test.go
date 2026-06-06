package fixture

import "testing"

func TestWorkIsDeterministic(t *testing.T) {
	if got, want := Work(1000), Work(1000); got != want {
		t.Fatalf("Work must be deterministic: got %d, want %d", got, want)
	}
	if got := Work(0); got != 0 {
		t.Fatalf("Work(0) = %d, want 0", got)
	}
}
