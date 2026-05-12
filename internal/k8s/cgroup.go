package k8s

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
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
			if _, statErr := os.Stat(filepath.Join(path, "cgroup.id")); statErr == nil {
				found = path
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("walk cgroup root: %w", err)
	}
	if found == "" {
		return 0, fmt.Errorf("no cgroup v2 directory found for Pod UID %s", podUID)
	}
	file, err := os.Open(filepath.Join(found, "cgroup.id"))
	if err != nil {
		return 0, fmt.Errorf("open cgroup.id: %w", err)
	}
	defer file.Close()
	var id uint64
	if _, err := fmt.Fscan(bufio.NewReader(file), &id); err != nil {
		return 0, fmt.Errorf("parse cgroup.id: %w", err)
	}
	return id, nil
}
