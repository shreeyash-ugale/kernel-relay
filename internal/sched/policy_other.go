//go:build !linux

package sched

import "errors"

// ErrUnavailable reports a platform without the SCHED_EXT class.
var ErrUnavailable = errors.New("SCHED_EXT requires Linux")

// SetPolicy is unsupported outside Linux.
func SetPolicy(int, uint32) error { return ErrUnavailable }
