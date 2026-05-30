package k8s

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type CgroupResolver struct {
	Root string
}

func (r CgroupResolver) ResolveCgroupID(ctx context.Context, podUID string) (uint64, error) {
	_ = ctx
	root := r.Root
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	normalized := strings.ReplaceAll(strings.ToLower(podUID), "-", "_")
	var found string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || found != "" || info == nil || !info.IsDir() {
			return nil
		}
		if strings.Contains(strings.ToLower(filepath.Base(path)), normalized) {
			found = path
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("walk cgroup root: %w", err)
	}
	if found == "" {
		return 0, fmt.Errorf("no cgroup v2 directory found for Pod UID %s", podUID)
	}
	return inodeCgroupID(found)
}

func inodeCgroupID(path string) (uint64, error) {
	out, err := exec.Command("stat", "-c", "%i", path).Output()
	if err != nil {
		return 0, fmt.Errorf("read cgroup inode: %w", err)
	}
	id, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cgroup inode: %w", err)
	}
	return id, nil
}
