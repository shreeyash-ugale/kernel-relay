#include "vmlinux.h"
#include <bpf/bpf_core_read.h>
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>
#include "kernel_relay.h"

char LICENSE[] SEC("license") = "GPL";

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 65536);
	__type(key, __u64);
	__type(value, __u64);
} leaf_cgroup_to_workload SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_LRU_HASH);
	__uint(max_entries, 65536);
	__type(key, struct flow_key);
	__type(value, struct worker_key);
} flow_to_worker SEC(".maps");

/*
 * Since Linux 6.10 the prototype is inet_csk_accept(sk, arg). fexit arguments
 * are positional, so the third slot is the return value: the accepted socket.
 */
SEC("fexit/inet_csk_accept")
int BPF_PROG(kernel_relay_accept, struct sock *listener, struct proto_accept_arg *arg,
	     struct sock *accepted)
{
	struct worker_key worker = {
		.cgroup_id = bpf_get_current_cgroup_id(),
		.tgid = bpf_get_current_pid_tgid() >> 32,
	};
	struct flow_key flow = {};

	if (!accepted ||
	    !bpf_map_lookup_elem(&leaf_cgroup_to_workload, &worker.cgroup_id))
		return 0;

	flow.source_ip = BPF_CORE_READ(accepted, __sk_common.skc_daddr);
	flow.destination_ip = BPF_CORE_READ(accepted, __sk_common.skc_rcv_saddr);
	flow.source_port = BPF_CORE_READ(accepted, __sk_common.skc_dport);
	flow.destination_port = BPF_CORE_READ(accepted, __sk_common.skc_num);
	bpf_map_update_elem(&flow_to_worker, &flow, &worker, BPF_ANY);
	return 0;
}
