// Package preflight checks that a node can run the agent. Checks never
// change host state.
package preflight

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

type CheckResult struct {
	Name string
	OK   bool
	Info string
}

type CheckReport struct {
	Items []CheckResult
}

func (r CheckReport) Passed() bool {
	for _, item := range r.Items {
		if !item.OK {
			return false
		}
	}
	return true
}

// RunChecks reports whether this node meets the agent's requirements for cfg.
func RunChecks(ctx context.Context, cfg config.DaemonConfig) CheckReport {
	items := []CheckResult{
		{Name: "os", OK: runtime.GOOS == "linux", Info: runtime.GOOS},
		{Name: "privileged", OK: geteuid() == 0, Info: "root is required to move IRQs and write cgroups"},
		{Name: "cgroup2", OK: fileExists("/sys/fs/cgroup/cgroup.controllers"), Info: "/sys/fs/cgroup"},
	}
	items = append(items, kernelFeatureItems(cfg.Mode, fileExists)...)
	for _, nic := range cfg.NICs {
		items = append(items, CheckResult{Name: "nic " + nic.Name, OK: directoryExists("/sys/class/net/" + nic.Name), Info: "/sys/class/net/" + nic.Name})
	}
	items = append(items, commandCheck(ctx, "uname", "-r"))
	return CheckReport{Items: items}
}

// kernelFeatureItems: BTF is needed by the meter in every mode; sched_ext
// only in sched mode.
func kernelFeatureItems(mode string, exists func(string) bool) []CheckResult {
	items := []CheckResult{{Name: "btf", OK: exists("/sys/kernel/btf/vmlinux"), Info: "/sys/kernel/btf/vmlinux"}}
	if mode == config.ModeSched {
		items = append(items, CheckResult{Name: "sched_ext", OK: exists("/sys/kernel/sched_ext/state"), Info: "/sys/kernel/sched_ext/state"})
	}
	return items
}

func (r CheckReport) String() string {
	var b strings.Builder
	for _, item := range r.Items {
		state := "FAIL"
		if item.OK {
			state = "PASS"
		}
		fmt.Fprintf(&b, "[%s] %-12s %s\n", state, item.Name, item.Info)
	}
	return b.String()
}

func commandCheck(ctx context.Context, name string, args ...string) CheckResult {
	path, err := exec.LookPath(name)
	if err != nil {
		return CheckResult{Name: name, Info: err.Error()}
	}
	out, err := exec.CommandContext(ctx, path, args...).Output()
	if err != nil {
		return CheckResult{Name: name, Info: err.Error()}
	}
	return CheckResult{Name: name, OK: true, Info: strings.TrimSpace(string(out))}
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
