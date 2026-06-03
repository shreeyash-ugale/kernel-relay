# Benchmarking Kernel Relay

Kernel Relay uses paired measurements. Each repetition measures the same client
and fixture workload twice: once with the default scheduler and once with
Kernel Relay enabled. Pairing keeps the traffic pattern, runtime, and host
configuration comparable within a repetition.

## Validation protocol

The published study uses ten independent repetitions. Each repetition has:

1. A 90-second default-scheduler sample.
2. A 90-second Kernel Relay sample.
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
logs, and CSV/JSON summaries. The study root contains manifest.txt and
traffic.csv.

## Reading the results

Fresh hint hits show that the XDP-to-scheduler handoff occurred for managed
workloads. They do not, by themselves, establish a cache or latency benefit.
Interpret cache events alongside throughput, CPU migrations, event support, and
the full range across all ten repetitions.

Detailed published summaries contain only sanitized aggregate data. The raw
reports remain available in the validated environment for audit and
reproduction.
