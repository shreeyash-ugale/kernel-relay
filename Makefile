GO ?= go

.PHONY: test build bpf loader release clean

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/scx-direct ./cmd/scx-direct

bpf:
	bash scripts/build-bpf.sh

loader:
	$(MAKE) -C loader

release: build bpf loader
	bash scripts/build-release.sh

clean:
	$(GO) clean
