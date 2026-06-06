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
	__uint(max_entries, 8);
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

static __always_inline void bump(__u32 key)
{
	__u64 *value = bpf_map_lookup_elem(&scheduler_stats, &key);
	if (value)
		__sync_fetch_and_add(value, 1);
}

static __always_inline void emit_event(struct task_struct *p, __u64 cgroup_id,
					       struct traffic_hint *hint, __s32 selected,
					       __u32 reason)
{
	struct scheduler_event *event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return;
	event->timestamp_ns = bpf_ktime_get_ns();
	event->cgroup_id = cgroup_id;
	event->sequence = hint ? hint->sequence : 0;
	event->hinted_cpu = hint ? hint->cpu : -1;
	event->selected_cpu = selected;
	event->reason = reason;
	event->pid = BPF_CORE_READ(p, pid);
	bpf_ringbuf_submit(event, 0);
}

static __always_inline __u32 threshold(void)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);
	return config && config->utilization_threshold ? config->utilization_threshold : 80;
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

s32 BPF_STRUCT_OPS(kernel_relay_select_cpu, struct task_struct *p, s32 prev_cpu,
			   u64 wake_flags)
{
	bool direct = false;
	s32 cpu = scx_bpf_select_cpu_dfl(p, prev_cpu, wake_flags, &direct);
	struct cgroup *cgroup = scx_bpf_task_cgroup(p);
	__u64 cgroup_id = cgroup ? BPF_CORE_READ(cgroup, kn, id) : 0;
	if (cgroup)
		bpf_cgroup_release(cgroup);
	__u64 *workload_id = bpf_map_lookup_elem(&leaf_cgroup_to_workload, &cgroup_id);
	if (!workload_id) {
		bump(REASON_MISSING);
		emit_event(p, cgroup_id, 0, cpu, REASON_MISSING);
		return cpu;
	}
	struct worker_key worker = { .cgroup_id = cgroup_id, .tgid = BPF_CORE_READ(p, tgid) };
	struct traffic_hint *hint = bpf_map_lookup_elem(&worker_hints, &worker);
	if (!hint) {
		bump(REASON_MISSING);
		emit_event(p, cgroup_id, 0, cpu, REASON_MISSING);
		return cpu;
	}

	__u64 now = bpf_ktime_get_ns();
	if (now < hint->timestamp_ns || now - hint->timestamp_ns > KERNEL_RELAY_HINT_TTL_NS) {
		bump(REASON_STALE);
		emit_event(p, cgroup_id, hint, cpu, REASON_STALE);
		return cpu;
	}

	if (hint->cpu >= KERNEL_RELAY_MAX_CPUS) {
		bump(REASON_INVALID_CPU);
		emit_event(p, cgroup_id, hint, cpu, REASON_INVALID_CPU);
		return cpu;
	}
	struct cpu_policy *policy = bpf_map_lookup_elem(&cpu_policy, &hint->cpu);
	if (!policy || !policy->online) {
		bump(REASON_INVALID_CPU);
		emit_event(p, cgroup_id, hint, cpu, REASON_INVALID_CPU);
		return cpu;
	}
	/*
	 * A traffic-processing CPU is useful only when the worker is already local
	 * to it. Forcing a cross-CPU handoff turns a locality hint into a migration;
	 * leave those cases to sched_ext's default placement.
	 */
	if (hint->cpu != (__u32)prev_cpu) {
		bump(REASON_DEFAULT_FALLBACK);
		emit_event(p, cgroup_id, hint, cpu, REASON_DEFAULT_FALLBACK);
		return cpu;
	}
	__u32 max_utilization = threshold();
	if (policy->utilization_pct >= max_utilization) {
		bump(REASON_OVERLOADED);
		__s32 fallback = same_numa_cpu(policy->numa_node, max_utilization);
		if (fallback >= 0) {
			bump(REASON_NUMA_FALLBACK);
			emit_event(p, cgroup_id, hint, fallback, REASON_NUMA_FALLBACK);
			scx_bpf_dsq_insert(p, SCX_DSQ_LOCAL_ON | fallback, SCX_SLICE_DFL, 0);
			return fallback;
		}
		bump(REASON_DEFAULT_FALLBACK);
		emit_event(p, cgroup_id, hint, cpu, REASON_DEFAULT_FALLBACK);
		return cpu;
	}

	bump(REASON_HIT);
	emit_event(p, cgroup_id, hint, hint->cpu, REASON_HIT);
	scx_bpf_dsq_insert(p, SCX_DSQ_LOCAL_ON | hint->cpu, SCX_SLICE_DFL, 0);
	return hint->cpu;
}

void BPF_STRUCT_OPS(kernel_relay_enqueue, struct task_struct *p, u64 enq_flags)
{
	/* select_cpu already chose the default CPU for unhinted work. */
	scx_bpf_dsq_insert(p, SCX_DSQ_LOCAL, SCX_SLICE_DFL, enq_flags);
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
	.init = (void *)kernel_relay_init,
	.exit = (void *)kernel_relay_exit,
	.flags = SCX_OPS_SWITCH_PARTIAL,
	.name = "kernel_relay",
};
