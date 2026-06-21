/* Shared definitions for kernel-relay BPF programs. Keep in sync with the Go
 * mirrors in internal/meter. */
#ifndef KERNEL_RELAY_H
#define KERNEL_RELAY_H

/* Per-CPU network time meter. net_ns is a cumulative estimate; the *_start
 * fields are 0 unless a sampled section is open. */
struct meter_cpu {
	__u64 net_ns;
	__u64 softirq_start;
	__u64 irq_start;
	__u64 in_net_softirq;
	__u64 nic_irqs; /* NIC queue interrupts taken, cumulative */
};

#define KR_IRQ_WORDS 16    /* nic_irq_bits covers IRQs 0-1023 */
#define KR_METER_SAMPLE 16 /* time 1 in 16 sections; a power of two */

#endif
