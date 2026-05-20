GO ?= go

.PHONY: test build bpf loader clean

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/xdp-sched ./cmd/xdp-sched

bpf:
	bash scripts/build-bpf.sh

loader:
	$(MAKE) -C loader

clean:
	$(GO) clean
