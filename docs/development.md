# Development

Develop with Go 1.25 or later. Build BPF objects and the loader on a supported Linux node.

```bash
go test ./...
go vet ./...
make build bpf loader
```

CI runs tests, vet, static analysis, ShellCheck, and repository policy checks. Linux integration validation compiles both BPF objects, loads the sched_ext consumer, and audits cleanup.
