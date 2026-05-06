//go:build windows

package preflight

func geteuid() int { return -1 }
