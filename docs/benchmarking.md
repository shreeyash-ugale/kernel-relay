# Benchmarking SCX-Direct Kernel Relay

SCX-Direct Kernel Relay uses paired measurements. Each repetition measures the same client
and fixture workload twice: once with the default scheduler and once with
SCX-Direct Kernel Relay enabled. Pairing keeps the traffic pattern, runtime, and host
configuration comparable within a repetition.

## Validation protocol

The validation study uses 10 independent repetitions. Each repetition has:

1. A 90-second default-scheduler sample.
2. A 90-second SCX-Direct Kernel Relay sample.
3. Duration-bound HTTP traffic for the full 90 seconds of each sample.
4. A cleanup gate that requires sched_ext to be disabled, pinned maps to be
   absent, and both temporary Pods to be deleted before the next repetition.

The client records successful HTTP requests and response bytes. The report
publishes requests per second and response bytes per second for baseline and
enabled samples. These are application-level traffic rates, not NIC line rate.

The benchmark records the exact perf event names. On the validated AMD host,
the supported cache event is l2_cache_misses_from_dc_misses. It is reported as
an L2-miss event and is not labelled as an LLC-miss event.

## Run the study

Stop the node service before running the isolated benchmark harness:

~~~bash
sudo systemctl stop kernel-relay
sudo env \
  RUNS=10 \
  PERF_BIN=/usr/lib/linux-tools/6.8.0-149-generic/perf \
  PERF_EVENTS=L1-dcache-load-misses,L1-icache-load-misses,l2_cache_misses_from_dc_misses,cpu-migrations \
  PERF_WINDOW_SECONDS=90 \
  TRAFFIC_SECONDS=90 \
  ./scripts/run-study.sh
~~~

The study writes one directory per repetition. Each contains raw baseline and
enabled perf output, traffic measurements, BPF maps and statistics, loader
logs, and CSV/JSON summaries. The study root contains the run manifest.

## Reading the results

Fresh hint hits record XDP-to-scheduler handoffs for managed workloads. Record
the configured perf event names, event support, and full range across all 10
repetitions with each local evaluation.

Detailed summaries contain only sanitized aggregate data. The raw
reports remain available in the validated environment for audit and
reproduction.
