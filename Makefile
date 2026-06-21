GO ?= go

.PHONY: test build bpf release clean

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/kernel-relay ./cmd/kernel-relay

bpf:
	bash scripts/build-bpf.sh

release: build bpf
	bash scripts/build-release.sh

clean:
	$(GO) clean
