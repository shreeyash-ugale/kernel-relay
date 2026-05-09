CC ?= cc
CFLAGS ?= -O2 -g -Wall -Wextra
LIBBPF_CFLAGS := $(shell pkg-config --cflags libbpf)
LIBBPF_LIBS := $(shell pkg-config --libs libbpf)

all: ../build/scx_direct_loader

../build/scx_direct_loader: scx_direct_loader.c
	mkdir -p ../build
	$(CC) $(CFLAGS) $(LIBBPF_CFLAGS) $< $(LIBBPF_LIBS) -o $@
