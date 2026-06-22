# Design rationale

When a NIC has fewer queues than the node has CPUs, all of its interrupt and
softirq work lands on a few CPUs. The kernel scheduler places application
threads on those same CPUs, so each packet burst delays them. Moving the
interrupts onto a smaller, dedicated set of CPUs, and keeping the workload off
it, removes that contention.

The set must be sized to the load. Too small and packets queue; too large and
CPUs sit idle that the workload could use. Kernel Relay therefore measures
network CPU time per CPU and resizes the set as load changes.

## Why not steer threads to their receive CPU

The first design did that: XDP recorded the receive CPU of each flow and a
sched_ext policy placed the accepting worker there. It did not help. A worker
serves many connections that receive-side scaling spreads over several CPUs, so
the hint flips constantly, and with few queues the receive CPUs are the scarcest
resource. See the [performance review](performance-review.md).

## Trade-offs

- Dedicating CPUs to interrupts removes them from the workload. At low load the
  sizer keeps the set small; at peak it gives the workload less CPU than the
  default placement would.
- A neighbor workload that is confined to the interrupt CPUs gets lower
  latency for the protected Pods and loses throughput itself. The default,
  `others.policy: share`, does not confine neighbors.
- Measuring network time needs BPF tracepoints, or a kernel built with
  `CONFIG_IRQ_TIME_ACCOUNTING`. In a VM the meter also needs `meterIRQCost`.
- The result comes from one VM testbed. Repeat the measurement on your own
  nodes before relying on it.
