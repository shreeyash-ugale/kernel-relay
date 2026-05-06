#ifndef SCX_DIRECT_H
#define SCX_DIRECT_H

#include <linux/bpf.h>
#include <linux/types.h>

#define SCX_DIRECT_HINT_TTL_NS 2000000ULL
#define SCX_DIRECT_MAX_EVENTS 4096

struct traffic_hint {
	__u32 cpu;
	__u32 pad;
	__u64 timestamp_ns;
	__u64 sequence;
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
