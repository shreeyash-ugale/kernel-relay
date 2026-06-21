package meter

import (
	"fmt"
	"time"
)

// irqWords is the size of the BPF nic_irq_bits map: 16 x 64 bits covers IRQs 0-1023.
const irqWords = 16

// irqBits packs IRQ numbers into the bitmap the BPF meter tests on each hard IRQ.
func irqBits(irqs []int) ([irqWords]uint64, error) {
	var bits [irqWords]uint64
	for _, irq := range irqs {
		if irq < 0 || irq >= irqWords*64 {
			return bits, fmt.Errorf("IRQ %d out of range 0-%d", irq, irqWords*64-1)
		}
		bits[irq>>6] |= 1 << (irq & 63)
	}
	return bits, nil
}

// withIRQCost adds irqs x cost to a measured network time: the per-interrupt
// delivery cost the kernel cannot see (VM exits in a guest).
func withIRQCost(netNS, irqs uint64, cost time.Duration) uint64 {
	return netNS + irqs*uint64(cost.Nanoseconds())
}
