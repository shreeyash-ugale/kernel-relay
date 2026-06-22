# Development

Develop with Go 1.25 or later. Build the BPF object on a Linux node with Clang,
libbpf and bpftool.

```bash
go test ./...
go vet ./...
make build bpf
```

CI runs tests, vet, static analysis, ShellCheck, and repository policy checks.
