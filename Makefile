GO ?= go

.PHONY: test build clean

test:
	$(GO) test ./...

build:
	$(GO) build -o bin/xdp-sched ./cmd/xdp-sched

clean:
	$(GO) clean
