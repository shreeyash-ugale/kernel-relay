// SPDX-License-Identifier: GPL-2.0
/*
 * Control programs for bench/v1-meter.sh: empty programs on each of the
 * meter's four tracepoints. Their BPF stats average is what stats collection
 * and the tracepoint site add to every run on this machine (stats time each
 * run with the kernel clock, which is slow in some VMs). V1 subtracts each
 * from the matching meter hook.
 */
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "GPL";

SEC("tp_btf/softirq_entry")
int BPF_PROG(f_softirq_entry, unsigned int vec)
{
	return 0;
}

SEC("tp_btf/softirq_exit")
int BPF_PROG(f_softirq_exit, unsigned int vec)
{
	return 0;
}

SEC("tp_btf/irq_handler_entry")
int BPF_PROG(f_irq_entry, int irq, struct irqaction *action)
{
	return 0;
}

SEC("tp_btf/irq_handler_exit")
int BPF_PROG(f_irq_exit, int irq, struct irqaction *action, int ret)
{
	return 0;
}
