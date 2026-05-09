#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_core_read.h>
#include "scx_direct.h"

char LICENSE[] SEC("license") = "GPL";

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, struct traffic_hint);
} cgroup_traffic_hints SEC(".maps");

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

SEC("struct_ops/scx_direct_select_cpu")
s32 scx_direct_select_cpu(struct task_struct *p, s32 prev_cpu, u64 wake_flags)
{
	bool direct = false;
	s32 cpu = scx_bpf_select_cpu_dfl(p, prev_cpu, wake_flags, &direct);
	__u64 cgroup_id = bpf_task_get_cgroup1(p, 0);
	struct traffic_hint *hint = bpf_map_lookup_elem(&cgroup_traffic_hints, &cgroup_id);
	if (!hint) {
		bump(REASON_MISSING);
		emit_event(p, cgroup_id, 0, cpu, REASON_MISSING);
		return cpu;
	}

	__u64 now = bpf_ktime_get_ns();
	if (now < hint->timestamp_ns || now - hint->timestamp_ns > SCX_DIRECT_HINT_TTL_NS) {
		bump(REASON_STALE);
		emit_event(p, cgroup_id, hint, cpu, REASON_STALE);
		return cpu;
	}

	if (!bpf_cpumask_test_cpu(hint->cpu, p->cpus_ptr)) {
		bump(REASON_INVALID_CPU);
		emit_event(p, cgroup_id, hint, cpu, REASON_INVALID_CPU);
		return cpu;
	}

	bump(REASON_HIT);
	emit_event(p, cgroup_id, hint, hint->cpu, REASON_HIT);
	scx_bpf_dispatch(p, SCX_DSQ_LOCAL_ON | hint->cpu, SCX_SLICE_DFL, 0);
	return hint->cpu;
}

SEC("struct_ops/scx_direct_enqueue")
void BPF_PROG(scx_direct_enqueue, struct task_struct *p, u64 enq_flags)
{
	scx_bpf_dispatch(p, SCX_DSQ_GLOBAL, SCX_SLICE_DFL, enq_flags);
}

SEC("struct_ops/scx_direct_init")
s32 BPF_PROG(scx_direct_init)
{
	scx_bpf_switch_all();
	return 0;
}

SEC("struct_ops/scx_direct_exit")
void BPF_PROG(scx_direct_exit, struct scx_exit_info *ei)
{
	(void)ei;
}

SEC(".struct_ops.link")
struct sched_ext_ops scx_direct_ops = {
	.select_cpu = (void *)scx_direct_select_cpu,
	.enqueue = (void *)scx_direct_enqueue,
	.init = (void *)scx_direct_init,
	.exit = (void *)scx_direct_exit,
	.name = "scx_direct",
};
