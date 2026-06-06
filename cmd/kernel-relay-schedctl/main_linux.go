//go:build linux

// kernel-relay-schedctl opts explicitly named processes into or out of
// SCHED_EXT. It exists because older util-linux chrt releases do not expose
// the SCHED_EXT policy.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	schedOther = 0
	schedExt   = 7
)

type schedAttr struct {
	size     uint32
	policy   uint32
	flags    uint64
	nice     int32
	priority uint32
	runtime  uint64
	deadline uint64
	period   uint64
	utilMin  uint32
	utilMax  uint32
}

func setPolicy(pid int, policy uint32) error {
	attr := schedAttr{size: uint32(unsafe.Sizeof(schedAttr{})), policy: policy}
	_, _, errno := unix.Syscall6(unix.SYS_SCHED_SETATTR, uintptr(pid), uintptr(unsafe.Pointer(&attr)), 0, 0, 0, 0)
	if errno != 0 {
		return fmt.Errorf("sched_setattr pid %d: %w", pid, errno)
	}
	return nil
}

func main() {
	if len(os.Args) < 3 || (os.Args[1] != "ext" && os.Args[1] != "other") {
		fmt.Fprintln(os.Stderr, "usage: kernel-relay-schedctl {ext|other} PID...")
		os.Exit(2)
	}
	policy := uint32(schedExt)
	if os.Args[1] == "other" {
		policy = schedOther
	}
	for _, argument := range os.Args[2:] {
		pid, err := strconv.Atoi(argument)
		if err != nil || pid <= 0 {
			fmt.Fprintf(os.Stderr, "invalid PID %q\n", argument)
			os.Exit(2)
		}
		if err := setPolicy(pid, policy); err != nil {
			if errors.Is(err, unix.EINVAL) && policy == schedExt {
				fmt.Fprintln(os.Stderr, "SCHED_EXT is unavailable on this kernel")
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
