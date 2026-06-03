GO ?= go

.PHONY: test build bpf loader acceptance release clean

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/kernel-relay ./cmd/kernel-relay

bpf:
	bash scripts/build-bpf.sh

loader:
	$(MAKE) -C loader

release: build bpf loader
	bash scripts/build-release.sh

acceptance: build bpf loader
	bash scripts/acceptance.sh

clean:
	$(GO) clean
