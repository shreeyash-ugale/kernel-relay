#ifndef KERNEL_RELAY_H
#define KERNEL_RELAY_H

#define KERNEL_RELAY_HINT_TTL_NS 2000000ULL
#define KERNEL_RELAY_MAX_EVENTS 4096
#define KERNEL_RELAY_MAX_CPUS 256

struct traffic_hint {
	__u32 cpu;
	__u32 pad;
	__u64 timestamp_ns;
	__u64 sequence;
};

struct flow_key {
	__u32 source_ip;
	__u32 destination_ip;
	__u16 source_port;
	__u16 destination_port;
};

struct worker_key {
	__u64 cgroup_id;
	__u32 tgid;
	__u32 pad;
};

struct scheduler_event {
	__u64 timestamp_ns;
	__u64 cgroup_id;
	__u64 sequence;
	__s32 hinted_cpu;
	__s32 selected_cpu;
	__u32 reason;
	__u32 pid;
};

struct cpu_policy {
	__u32 numa_node;
	__u32 utilization_pct;
	__u32 online;
	__u32 pad;
};

struct scheduler_config {
	__u32 utilization_threshold;
	__u32 pad;
};

enum scheduler_reason {
	REASON_HIT = 1,
	REASON_MISSING = 2,
	REASON_STALE = 3,
	REASON_INVALID_CPU = 4,
	REASON_OVERLOADED = 5,
	REASON_NUMA_FALLBACK = 6,
	REASON_DEFAULT_FALLBACK = 7,
};

#endif
