#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>
#include "kernel_relay.h"
char LICENSE[] SEC("license") = "GPL";

#define KERNEL_RELAY_ETH_P_IP 0x0800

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

static __always_inline int bump(__u32 key)
{
	__u64 *value = bpf_map_lookup_elem(&scheduler_stats, &key);
	if (value)
		__sync_fetch_and_add(value, 1);
	return 0;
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
	if (ip->protocol != IPPROTO_TCP)
		return XDP_PASS;
	struct tcphdr *tcp = (void *)ip + ip->ihl * 4;
	if ((void *)(tcp + 1) > data_end)
		return XDP_PASS;

	__u32 dst = ip->daddr;
	__u64 *workload_id = bpf_map_lookup_elem(&pod_ip_to_workload, &dst);
	if (!workload_id)
		return XDP_PASS;

	struct flow_key flow = {
		.source_ip = ip->saddr, .destination_ip = ip->daddr,
		.source_port = tcp->source, .destination_port = bpf_ntohs(tcp->dest),
	};
	struct worker_key *worker = bpf_map_lookup_elem(&flow_to_worker, &flow);
	if (!worker)
		return XDP_PASS;
	struct traffic_hint hint = {
		.cpu = bpf_get_smp_processor_id(),
		.timestamp_ns = bpf_ktime_get_ns(),
	};
	struct traffic_hint *previous = bpf_map_lookup_elem(&worker_hints, worker);
	if (previous)
		hint.sequence = previous->sequence + 1;
	bpf_map_update_elem(&worker_hints, worker, &hint, BPF_ANY);
	bump(0);
	return XDP_PASS;
}
