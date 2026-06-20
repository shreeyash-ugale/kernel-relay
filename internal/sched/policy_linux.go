//go:build linux

package sched

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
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

// ErrUnavailable reports a kernel without the SCHED_EXT class.
var ErrUnavailable = errors.New("SCHED_EXT is unavailable on this kernel")

// SetPolicy calls sched_setattr(2). util-linux chrt releases before 2.40 do not
// know SCHED_EXT, so the syscall is issued directly.
func SetPolicy(tid int, policy uint32) error {
	attr := schedAttr{size: uint32(unsafe.Sizeof(schedAttr{})), policy: policy}
	_, _, errno := unix.Syscall(unix.SYS_SCHED_SETATTR, uintptr(tid), uintptr(unsafe.Pointer(&attr)), 0)
	switch {
	case errno == 0, errno == unix.ESRCH:
		return nil
	case errno == unix.EINVAL && policy == PolicyExt:
		return fmt.Errorf("sched_setattr tid %d: %w", tid, ErrUnavailable)
	default:
		return fmt.Errorf("sched_setattr tid %d: %w", tid, errno)
	}
}
