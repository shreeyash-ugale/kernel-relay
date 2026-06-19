#ifndef KERNEL_RELAY_H
#define KERNEL_RELAY_H

#define KERNEL_RELAY_HINT_TTL_NS 2000000ULL
#define KERNEL_RELAY_MAX_EVENTS 4096
#define KERNEL_RELAY_MAX_CPUS 256
#define KERNEL_RELAY_STATS_SLOTS 16

/*
 * XDP rewrites a worker hint only when the stored timestamp is older than
 * TTL >> KERNEL_RELAY_REFRESH_SHIFT. A 2 ms TTL gives a 250 us refresh
 * interval, so a fresh hint never ages past the TTL while a flow keeps
 * receiving packets, and most packets do not write shared memory.
 */
#define KERNEL_RELAY_REFRESH_SHIFT 3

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

/* scheduler_config.flags */
#define KERNEL_RELAY_FLAG_EVENTS (1U << 0)    /* emit per-decision ring buffer events */
#define KERNEL_RELAY_FLAG_IDLE_HINT (1U << 1) /* use a hint only when its CPU is idle */
#define KERNEL_RELAY_FLAG_LOCAL_DSQ (1U << 2) /* original enqueue: per-CPU local DSQ only */
#define KERNEL_RELAY_FLAG_WAKE_SYNC (1U << 3) /* original fallback: honor sync wakeups */
#define KERNEL_RELAY_FLAG_AVOID_RX (1U << 4)  /* place wakeups on idle CPUs that are not receiving */

struct scheduler_config {
	__u32 utilization_threshold;
	__u32 flags;
	__u64 hint_ttl_ns; /* 0 selects KERNEL_RELAY_HINT_TTL_NS */
};

enum scheduler_reason {
	REASON_HIT = 1,
	REASON_MISSING = 2,
	REASON_STALE = 3,
	REASON_INVALID_CPU = 4,
	REASON_OVERLOADED = 5,
	REASON_NUMA_FALLBACK = 6,
	REASON_DEFAULT_FALLBACK = 7,
	REASON_HINT_BUSY = 8,
};

/* scheduler_stats slots written by the XDP informant. */
enum informant_stat {
	STAT_XDP_HINT_WRITE = 0,
	STAT_XDP_HINT_SKIP = 9,
};

#endif
