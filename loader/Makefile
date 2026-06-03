CC ?= cc
CFLAGS ?= -O2 -g -Wall -Wextra
LIBBPF_CFLAGS := $(shell pkg-config --cflags libbpf)
LIBBPF_LIBS := $(shell pkg-config --libs libbpf)

all: ../build/kernel_relay_loader

../build/kernel_relay_loader: kernel_relay_loader.c
	mkdir -p ../build
	$(CC) $(CFLAGS) $(LIBBPF_CFLAGS) $< $(LIBBPF_LIBS) -o $@
