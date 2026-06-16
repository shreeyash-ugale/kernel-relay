#include "scx_compat.bpf.h"
#include "kernel_relay.h"

char LICENSE[] SEC("license") = "GPL";

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, struct traffic_hint);
} workload_traffic_hints SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, __u64);
} leaf_cgroup_to_workload SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, struct worker_key);
	__type(value, struct traffic_hint);
} worker_hints SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__uint(max_entries, KERNEL_RELAY_STATS_SLOTS);
	__type(key, __u32);
	__type(value, __u64);
} scheduler_stats SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 20);
} events SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, KERNEL_RELAY_MAX_CPUS);
	__type(key, __u32);
	__type(value, struct cpu_policy);
} cpu_policy SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, 1);
	__type(key, __u32);
	__type(value, struct scheduler_config);
} scheduler_config SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, KERNEL_RELAY_MAX_CPUS);
	__type(key, __u32);
	__type(value, __u64);
} rx_recent SEC(".maps");

/*
 * Per-CPU counters need no atomic read-modify-write: select_cpu runs with
 * preemption disabled and each reason owns its own slot.
 */
static __always_inline void bump(__u32 key)
{
	__u64 *value = bpf_map_lookup_elem(&scheduler_stats, &key);
	if (value)
		*value += 1;
}

static __always_inline void emit_event(struct task_struct *p, __u64 cgroup_id,
				       __u64 sequence, __s32 hinted, __s32 selected,
				       __u32 reason)
{
	struct scheduler_event *event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return;
	event->timestamp_ns = bpf_ktime_get_ns();
	event->cgroup_id = cgroup_id;
	event->sequence = sequence;
	event->hinted_cpu = hinted;
	event->selected_cpu = selected;
	event->reason = reason;
	event->pid = BPF_CORE_READ(p, pid);
	bpf_ringbuf_submit(event, 0);
}

struct numa_scan {
	__u32 numa_node;
	__u32 max_utilization;
	__u32 best_utilization;
	__s32 selected;
};

static long select_same_numa_cpu(__u32 cpu, void *data)
{
	struct numa_scan *scan = data;
	struct cpu_policy *policy = bpf_map_lookup_elem(&cpu_policy, &cpu);
	if (!policy || !policy->online || policy->numa_node != scan->numa_node ||
	    policy->utilization_pct >= scan->max_utilization)
		return 0;
	if (policy->utilization_pct < scan->best_utilization) {
		scan->selected = cpu;
		scan->best_utilization = policy->utilization_pct;
	}
	return 0;
}

static __always_inline __s32 same_numa_cpu(__u32 numa_node, __u32 max_utilization)
{
	struct numa_scan scan = {
		.numa_node = numa_node,
		.max_utilization = max_utilization,
		.best_utilization = 101,
		.selected = -1,
	};
	bpf_loop(KERNEL_RELAY_MAX_CPUS, select_same_numa_cpu, &scan, 0);
	return scan.selected;
}

struct rx_scan {
	struct task_struct *p;
	__u32 start;
	__u32 nr_cpus;
	__u64 now;
	__u64 ttl;
	__s32 selected;
};

static long find_quiet_idle_cpu(__u32 i, void *data)
{
	struct rx_scan *scan = data;
	__u32 cpu, key;
	__u64 *seen;

	if (i >= scan->nr_cpus)
		return 1;
	cpu = (scan->start + i) % scan->nr_cpus;
	key = cpu;
	seen = bpf_map_lookup_elem(&rx_recent, &key);
	if (!seen || scan->now - READ_ONCE(*seen) <= scan->ttl ||
	    !bpf_cpumask_test_cpu(cpu, scan->p->cpus_ptr) ||
	    !scx_bpf_test_and_clear_cpu_idle(cpu))
		return 0;
	scan->selected = cpu;
	return 1;
}

/* First idle CPU, from prev_cpu on, that has not received Pod traffic within ttl; -1 if none. */
static __always_inline __s32 quiet_idle_cpu(struct task_struct *p, s32 prev_cpu, __u64 ttl)
{
	struct rx_scan scan = {
		.p = p,
		.start = prev_cpu,
		.nr_cpus = scx_bpf_nr_cpu_ids(),
		.now = bpf_ktime_get_ns(),
		.ttl = ttl,
		.selected = -1,
	};
	if (scan.nr_cpus == 0 || scan.nr_cpus > KERNEL_RELAY_MAX_CPUS)
		return -1;
	bpf_loop(KERNEL_RELAY_MAX_CPUS, find_quiet_idle_cpu, &scan, 0);
	return scan.selected;
}

/*
 * The acceptor keys workers by bpf_get_current_cgroup_id(), which is the
 * task's cgroup on the default (v2) hierarchy. Read the same identity here
 * instead of scx_bpf_task_cgroup(), which returns the CPU-controller cgroup
 * (it can be an ancestor) and needs an acquire/release pair on every wakeup.
 */
static __always_inline __u64 task_cgroup_id(struct task_struct *p)
{
	return BPF_CORE_READ(p, cgroups, dfl_cgrp, kn, id);
}

struct decision {
	__s32 cpu;      /* chosen CPU, or -1 to use the default path */
	__u32 reason;
	__s32 hinted;   /* hinted CPU for events, or -1 */
	__u64 sequence;
	bool claimed;   /* cpu is idle and already claimed: dispatch directly */
};

static __always_inline void decide(struct task_struct *p, s32 prev_cpu,
				   struct scheduler_config *config, __u64 cgroup_id,
				   struct decision *d)
{
	d->cpu = -1;
	d->hinted = -1;
	d->sequence = 0;
	d->claimed = false;

	if (!bpf_map_lookup_elem(&leaf_cgroup_to_workload, &cgroup_id)) {
		d->reason = REASON_MISSING;
		return;
	}
	struct worker_key worker = { .cgroup_id = cgroup_id, .tgid = BPF_CORE_READ(p, tgid) };
	struct traffic_hint *hint = bpf_map_lookup_elem(&worker_hints, &worker);
	if (!hint) {
		d->reason = REASON_MISSING;
		return;
	}

	/* XDP rewrites the hint in place; read each field once. */
	__u32 hinted = READ_ONCE(hint->cpu);
	__u64 stamp = READ_ONCE(hint->timestamp_ns);
	__u64 ttl = config && config->hint_ttl_ns ? config->hint_ttl_ns : KERNEL_RELAY_HINT_TTL_NS;
	__u64 now = bpf_ktime_get_ns();

	d->hinted = hinted;
	d->sequence = READ_ONCE(hint->sequence);
	if (now < stamp || now - stamp > ttl) {
		d->reason = REASON_STALE;
		return;
	}
	if (hinted >= KERNEL_RELAY_MAX_CPUS ||
	    !bpf_cpumask_test_cpu(hinted, p->cpus_ptr)) {
		d->reason = REASON_INVALID_CPU;
		return;
	}

	if (config && (config->flags & KERNEL_RELAY_FLAG_IDLE_HINT)) {
		/*
		 * Idle-hint mode: move the worker to the receive CPU only when that
		 * CPU is idle right now. The wakeup never queues behind a running
		 * task, so locality costs no extra wakeup latency.
		 */
		if (scx_bpf_test_and_clear_cpu_idle(hinted)) {
			d->cpu = hinted;
			d->reason = REASON_HIT;
			d->claimed = true;
		} else {
			d->reason = REASON_HINT_BUSY;
		}
		return;
	}

	/*
	 * Sticky mode (original policy): keep a worker on the CPU that received
	 * its traffic when it already ran there and that CPU is under the
	 * utilization threshold, even if another CPU is idle.
	 */
	struct cpu_policy *policy = bpf_map_lookup_elem(&cpu_policy, &hinted);
	if (!policy || !policy->online) {
		d->reason = REASON_INVALID_CPU;
		return;
	}
	if (hinted != (__u32)prev_cpu) {
		d->reason = REASON_DEFAULT_FALLBACK;
		return;
	}
	__u32 max_utilization = config && config->utilization_threshold ?
		config->utilization_threshold : 80;
	if (policy->utilization_pct < max_utilization) {
		d->cpu = hinted;
		d->reason = REASON_HIT;
		return;
	}
	bump(REASON_OVERLOADED);
	__s32 fallback = same_numa_cpu(policy->numa_node, max_utilization);
	if (fallback >= 0 && bpf_cpumask_test_cpu(fallback, p->cpus_ptr)) {
		d->cpu = fallback;
		d->reason = REASON_NUMA_FALLBACK;
		return;
	}
	d->reason = REASON_DEFAULT_FALLBACK;
}

s32 BPF_STRUCT_OPS(kernel_relay_select_cpu, struct task_struct *p, s32 prev_cpu,
		   u64 wake_flags)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);
	__u64 cgroup_id = task_cgroup_id(p);
	struct decision d;
	s32 cpu;

	if (config && (config->flags & KERNEL_RELAY_FLAG_AVOID_RX)) {
		__u64 ttl = config->hint_ttl_ns ?: KERNEL_RELAY_HINT_TTL_NS;

		d = (struct decision){ .hinted = -1 };
		d.cpu = quiet_idle_cpu(p, prev_cpu, ttl);
		d.claimed = d.cpu >= 0;
		d.reason = d.claimed ? REASON_HIT : REASON_DEFAULT_FALLBACK;
	} else {
		decide(p, prev_cpu, config, cgroup_id, &d);
	}

	if (d.cpu >= 0) {
		cpu = d.cpu;
		/*
		 * A claimed idle CPU takes the task on the local DSQ immediately.
		 * Sticky placements keep the original queue-on-CPU behavior.
		 */
		scx_bpf_dsq_insert(p, d.claimed ? SCX_DSQ_LOCAL : SCX_DSQ_LOCAL_ON | cpu,
				   SCX_SLICE_DFL, 0);
	} else {
		/*
		 * Ask the default policy only on fallback. Calling it first and then
		 * overriding it would clear an idle CPU's idle bit with no task sent
		 * there, hiding that CPU from other wakeups.
		 */
		bool idle = false;
		/*
		 * Socket wakeups come from softirq with SCX_WAKE_SYNC set, and the
		 * default picker then moves the worker onto the waker's CPU, which
		 * is the receive CPU. With few RX queues that piles every worker
		 * onto the softirq CPUs while the rest of the machine idles. Drop
		 * the sync hint so the default picker prefers prev_cpu or an idle
		 * CPU.
		 */
		u64 flags = wake_flags;
		if (!config || !(config->flags & KERNEL_RELAY_FLAG_WAKE_SYNC))
			flags &= ~(u64)SCX_WAKE_SYNC;
		cpu = scx_bpf_select_cpu_dfl(p, prev_cpu, flags, &idle);
		if (idle)
			scx_bpf_dsq_insert(p, SCX_DSQ_LOCAL, SCX_SLICE_DFL, 0);
	}

	bump(d.reason);
	if (config && (config->flags & KERNEL_RELAY_FLAG_EVENTS))
		emit_event(p, cgroup_id, d.sequence, d.hinted, cpu, d.reason);
	return cpu;
}

void BPF_STRUCT_OPS(kernel_relay_enqueue, struct task_struct *p, u64 enq_flags)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);

	/*
	 * Reached only when select_cpu found no idle CPU. A per-CPU local DSQ
	 * strands the task behind whatever runs there; in partial-switch mode
	 * that includes every CFS task (ksoftirqd on receive CPUs) because the
	 * ext class ranks below fair. The shared global DSQ is work conserving:
	 * the first CPU that runs out of work takes the task.
	 */
	if (config && (config->flags & KERNEL_RELAY_FLAG_LOCAL_DSQ))
		scx_bpf_dsq_insert(p, SCX_DSQ_LOCAL, SCX_SLICE_DFL, enq_flags);
	else
		scx_bpf_dsq_insert(p, SCX_DSQ_GLOBAL, SCX_SLICE_DFL, enq_flags);
}

void BPF_STRUCT_OPS(kernel_relay_cpu_release, s32 cpu, struct scx_cpu_release_args *args)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);

	/*
	 * A higher sched class (CFS: ksoftirqd, kubelet, containerd) took this
	 * CPU. Tasks already on its local DSQ would wait until that class goes
	 * idle; send them back through enqueue so another CPU can run them.
	 */
	if (!config || !(config->flags & KERNEL_RELAY_FLAG_LOCAL_DSQ))
		scx_bpf_reenqueue_local();
}

s32 BPF_STRUCT_OPS(kernel_relay_init)
{
	return 0;
}

void BPF_STRUCT_OPS(kernel_relay_exit, struct scx_exit_info *ei)
{
	(void)ei;
}

SEC(".struct_ops.link")
struct sched_ext_ops kernel_relay_ops = {
	.select_cpu = (void *)kernel_relay_select_cpu,
	.enqueue = (void *)kernel_relay_enqueue,
	.cpu_release = (void *)kernel_relay_cpu_release,
	.init = (void *)kernel_relay_init,
	.exit = (void *)kernel_relay_exit,
	.flags = SCX_OPS_SWITCH_PARTIAL,
	.name = "kernel_relay",
};
