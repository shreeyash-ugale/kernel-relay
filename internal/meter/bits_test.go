package meter

import (
	"testing"
	"time"
)

func TestIRQBits(t *testing.T) {
	bits, err := irqBits([]int{78, 79, 82, 0, 1023})
	if err != nil {
		t.Fatal(err)
	}
	if bits[1] != 1<<(78-64)|1<<(79-64)|1<<(82-64) {
		t.Errorf("word 1 = %#x", bits[1])
	}
	if bits[0] != 1 || bits[15] != 1<<63 {
		t.Errorf("word 0 = %#x, word 15 = %#x", bits[0], bits[15])
	}
	for _, bad := range []int{-1, 1024} {
		if _, err := irqBits([]int{bad}); err == nil {
			t.Errorf("irq %d accepted", bad)
		}
	}
}

func TestWithIRQCost(t *testing.T) {
	if got := withIRQCost(1000, 30, 2*time.Microsecond); got != 1000+30*2000 {
		t.Fatalf("got %d", got)
	}
	if got := withIRQCost(1000, 30, 0); got != 1000 {
		t.Fatalf("zero cost: got %d", got)
	}
}
