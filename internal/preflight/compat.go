package preflight

import "os"

// os.Geteuid is not available on Windows. Keep the check isolated so the Go
// control plane remains buildable for local development on Windows.
func geteuid() int {
	if os.Getenv("SCX_DIRECT_ASSUME_ROOT") == "1" {
		return 0
	}
	return -1
}
