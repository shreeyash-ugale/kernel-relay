//go:build !windows

package preflight

import "syscall"

func geteuid() int { return syscall.Geteuid() }
