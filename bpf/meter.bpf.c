// SPDX-License-Identifier: GPL-2.0
/*
 * Network CPU-time meter. Estimates the time each CPU spends in NET_RX/NET_TX
 * softirqs and in the hard IRQ handlers of NIC queue IRQs, as a per-CPU
 * counter that user space reads once a second. It also counts NIC interrupts
 * per CPU, so user space can add the delivery cost the kernel cannot see
 * (VM exits in a guest; see meterIRQCost).
 *
 * Reading the clock is the expensive part: in a KVM guest whose TSC the
 * kernel marked unstable, every read of kvm-clock goes through one shared
 * cache line, a few hundred ns under load. So the meter times a random
 * 1-in-KR_METER_SAMPLE sample of sections and scales each by
 * KR_METER_SAMPLE. The estimate is unbiased; the other sections cost one map
 * lookup, one random number and a few stores.
 *
 * No per-packet hook, no hash map, no ring buffer.
 */
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>
#include "kernel_relay.h"

char LICENSE[] SEC("license") = "GPL";

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__uint(max_entries, 1);
	__type(key, __u32);
	__type(value, struct meter_cpu);
} meter_cpu SEC(".maps");

/* Bitmap of NIC queue IRQ numbers. Written by user space before attach. */
struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, KR_IRQ_WORDS);
	__type(key, __u32);
	__type(value, __u64);
} nic_irq_bits SEC(".maps");

static __always_inline struct meter_cpu *slot(void)
{
	__u32 key = 0;
	return bpf_map_lookup_elem(&meter_cpu, &key);
}

static __always_inline bool is_net_vec(unsigned int vec)
{
	return vec == NET_RX_SOFTIRQ || vec == NET_TX_SOFTIRQ;
}

static __always_inline bool is_nic_irq(int irq)
{
	__u32 word = (__u32)irq >> 6;
	__u64 *bits;

	if (irq < 0 || word >= KR_IRQ_WORDS)
		return false;
	bits = bpf_map_lookup_elem(&nic_irq_bits, &word);
	return bits && (*bits & (1ull << (irq & 63)));
}

static __always_inline bool sampled(void)
{
	return (bpf_get_prandom_u32() & (KR_METER_SAMPLE - 1)) == 0;
}

SEC("tp_btf/softirq_entry")
int BPF_PROG(meter_softirq_entry, unsigned int vec)
{
	struct meter_cpu *m;

	if (!is_net_vec(vec) || !(m = slot()))
		return 0;
	m->in_net_softirq = 1;
	if (sampled())
		m->softirq_start = bpf_ktime_get_ns();
	return 0;
}

SEC("tp_btf/softirq_exit")
int BPF_PROG(meter_softirq_exit, unsigned int vec)
{
	struct meter_cpu *m;

	if (!is_net_vec(vec) || !(m = slot()))
		return 0;
	m->in_net_softirq = 0;
	if (m->softirq_start) {
		m->net_ns += (bpf_ktime_get_ns() - m->softirq_start) * KR_METER_SAMPLE;
		m->softirq_start = 0;
	}
	return 0;
}

SEC("tp_btf/irq_handler_entry")
int BPF_PROG(meter_irq_entry, int irq, struct irqaction *action)
{
	struct meter_cpu *m;

	if (!is_nic_irq(irq) || !(m = slot()))
		return 0;
	m->nic_irqs++;
	/* An IRQ inside a network softirq is part of that softirq's time. */
	if (!m->in_net_softirq && sampled())
		m->irq_start = bpf_ktime_get_ns();
	return 0;
}

SEC("tp_btf/irq_handler_exit")
int BPF_PROG(meter_irq_exit, int irq, struct irqaction *action, int ret)
{
	struct meter_cpu *m;

	if (!is_nic_irq(irq) || !(m = slot()) || !m->irq_start)
		return 0;
	m->net_ns += (bpf_ktime_get_ns() - m->irq_start) * KR_METER_SAMPLE;
	m->irq_start = 0;
	return 0;
}
