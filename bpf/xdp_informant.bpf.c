#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>
#include "kernel_relay.h"
char LICENSE[] SEC("license") = "GPL";

#define KERNEL_RELAY_ETH_P_IP 0x0800

#ifndef READ_ONCE
#define READ_ONCE(x) (*(volatile typeof(x) *)&(x))
#endif
#ifndef WRITE_ONCE
#define WRITE_ONCE(x, v) (*(volatile typeof(x) *)&(x) = (v))
#endif

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 65536);
	__type(key, __u32);
	__type(value, __u64);
} pod_ip_to_workload SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, __u64);
} leaf_cgroup_to_workload SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, struct traffic_hint);
} workload_traffic_hints SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, struct flow_key);
	__type(value, struct worker_key);
} flow_to_worker SEC(".maps");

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

/* Last time each CPU received traffic for a tracked Pod; one writer per slot. */
struct {
	__uint(type, BPF_MAP_TYPE_ARRAY);
	__uint(max_entries, KERNEL_RELAY_MAX_CPUS);
	__type(key, __u32);
	__type(value, __u64);
} rx_recent SEC(".maps");

/* Per-CPU slot owned by this program; no atomic read-modify-write needed. */
static __always_inline void bump(__u32 key)
{
	__u64 *value = bpf_map_lookup_elem(&scheduler_stats, &key);
	if (value)
		*value += 1;
}

static __always_inline __u64 refresh_interval(void)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);
	__u64 ttl = config && config->hint_ttl_ns ? config->hint_ttl_ns : KERNEL_RELAY_HINT_TTL_NS;
	return ttl >> KERNEL_RELAY_REFRESH_SHIFT;
}

static __always_inline bool avoid_rx_enabled(void)
{
	__u32 key = 0;
	struct scheduler_config *config = bpf_map_lookup_elem(&scheduler_config, &key);
	return config && (config->flags & KERNEL_RELAY_FLAG_AVOID_RX);
}

SEC("xdp")
int xdp_informant(struct xdp_md *ctx)
{
	void *data = (void *)(long)ctx->data;
	void *data_end = (void *)(long)ctx->data_end;
	struct ethhdr *eth = data;
	if ((void *)(eth + 1) > data_end || eth->h_proto != bpf_htons(KERNEL_RELAY_ETH_P_IP))
		return XDP_PASS;

	struct iphdr *ip = (void *)(eth + 1);
	if ((void *)(ip + 1) > data_end)
		return XDP_PASS;
	if (ip->protocol != IPPROTO_TCP || ip->ihl < 5)
		return XDP_PASS;
	struct tcphdr *tcp = (void *)ip + ip->ihl * 4;
	if ((void *)(tcp + 1) > data_end)
		return XDP_PASS;

	__u32 dst = ip->daddr;
	if (!bpf_map_lookup_elem(&pod_ip_to_workload, &dst))
		return XDP_PASS;

	if (avoid_rx_enabled()) {
		__u32 rx_cpu = bpf_get_smp_processor_id();
		__u64 *seen = bpf_map_lookup_elem(&rx_recent, &rx_cpu);
		__u64 stamp = bpf_ktime_get_ns();
		if (seen && stamp - READ_ONCE(*seen) >= refresh_interval())
			WRITE_ONCE(*seen, stamp);
	}

	struct flow_key flow = {
		.source_ip = ip->saddr, .destination_ip = ip->daddr,
		.source_port = tcp->source, .destination_port = bpf_ntohs(tcp->dest),
	};
	struct worker_key *worker = bpf_map_lookup_elem(&flow_to_worker, &flow);
	if (!worker)
		return XDP_PASS;

	__u32 cpu = bpf_get_smp_processor_id();
	__u64 now = bpf_ktime_get_ns();
	struct traffic_hint *previous = bpf_map_lookup_elem(&worker_hints, worker);
	if (previous) {
		/*
		 * Refresh the existing value in place. bpf_map_update_elem() on an
		 * LRU hash allocates a new element and takes the LRU lock for every
		 * packet; an in-place write costs one cache line. Write at most once
		 * per refresh interval per worker. A worker that serves several
		 * connections receives on several RSS CPUs, so a "write on CPU
		 * change" rule would still rewrite (and bounce the cache line
		 * between receive CPUs) on nearly every packet.
		 */
		if (now - READ_ONCE(previous->timestamp_ns) < refresh_interval()) {
			bump(STAT_XDP_HINT_SKIP);
			return XDP_PASS;
		}
		WRITE_ONCE(previous->cpu, cpu);
		WRITE_ONCE(previous->timestamp_ns, now);
		WRITE_ONCE(previous->sequence, previous->sequence + 1);
		bump(STAT_XDP_HINT_WRITE);
		return XDP_PASS;
	}

	struct traffic_hint hint = { .cpu = cpu, .timestamp_ns = now };
	bpf_map_update_elem(&worker_hints, worker, &hint, BPF_ANY);
	bump(STAT_XDP_HINT_WRITE);
	return XDP_PASS;
}
