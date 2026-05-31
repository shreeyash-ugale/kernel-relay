package preflight

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/shreeyash-ugale/scx-direct/internal/config"
)

type Item struct {
	Name string
	OK   bool
	Info string
}

type Report struct {
	Items []Item
}

func (r Report) Ready() bool {
	for _, item := range r.Items {
		if !item.OK {
			return false
		}
	}
	return true
}

func Check(ctx context.Context, cfg config.Config) Report {
	items := []Item{
		{Name: "os", OK: runtime.GOOS == "linux", Info: runtime.GOOS},
		{Name: "privileged", OK: geteuid() == 0, Info: "root is required for BPF attachment"},
	}
	for _, command := range []string{"bpftool", "clang", "ip", "kubectl"} {
		path, err := exec.LookPath(command)
		items = append(items, Item{Name: command, OK: err == nil, Info: pathOrError(path, err)})
	}
	items = append(items, kernelFeatureItems(fileExists)...)
	items = append(items, Item{Name: "bpffs", OK: directoryExists(cfg.MapDir) || directoryExists("/sys/fs/bpf"), Info: cfg.MapDir})
	items = append(items, commandCheck(ctx, "k3s", "--version"))
	items = append(items, commandCheck(ctx, "uname", "-r"))
	return Report{Items: items}
}

func kernelFeatureItems(exists func(string) bool) []Item {
	return []Item{
		{Name: "btf", OK: exists("/sys/kernel/btf/vmlinux"), Info: "/sys/kernel/btf/vmlinux"},
		{Name: "sched_ext", OK: exists("/sys/kernel/sched_ext/state"), Info: "/sys/kernel/sched_ext/state"},
	}
}

func (r Report) String() string {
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

func commandCheck(ctx context.Context, name string, args ...string) Item {
	path, err := exec.LookPath(name)
	if err != nil {
		return Item{Name: name, Info: err.Error()}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	out, err := cmd.Output()
	if err != nil {
		return Item{Name: name, Info: err.Error()}
	}
	return Item{Name: name, OK: true, Info: strings.TrimSpace(string(out))}
}

func pathOrError(path string, err error) string {
	if err != nil {
		return err.Error()
	}
	return path
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
