package k8s

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// LeafCgroup is one container's cgroup-v2 directory. Its inode is the ID the
// kernel reports for tasks in that cgroup.
type LeafCgroup struct {
	Path string
	ID   uint64
}

// CgroupResolver finds the leaf container cgroups of a Pod in the unified
// hierarchy. It matches the Pod-level directory by UID and then the container
// directories by runtime container ID, so the sandbox (pause) cgroup is never
// returned. Both the systemd layout (kubepods-…-pod<uid>.slice/
// cri-containerd-<id>.scope) and the cgroupfs layout (pod<uid>/<id>) match.
type CgroupResolver struct {
	Root string
	// Inode returns a directory's inode; nil selects the stat-based default.
	Inode func(string) (uint64, error)
}

func (r CgroupResolver) LeafCgroups(ctx context.Context, pod PodInfo) ([]LeafCgroup, error) {
	if len(pod.ContainerIDs) == 0 {
		return nil, fmt.Errorf("no running containers in Pod %s/%s", pod.Namespace, pod.Name)
	}
	root := r.Root
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	podDir, err := findPodDir(ctx, root, pod.UID)
	if err != nil {
		return nil, err
	}
	inode := r.Inode
	if inode == nil {
		inode = inodeCgroupID
	}
	var leaves []LeafCgroup
	for _, id := range pod.ContainerIDs {
		dir, err := findContainerDir(podDir, id)
		if err != nil {
			return nil, err
		}
		cgroupID, err := inode(dir)
		if err != nil {
			return nil, err
		}
		leaves = append(leaves, LeafCgroup{Path: dir, ID: cgroupID})
	}
	return leaves, nil
}

// findPodDir returns the first directory whose name carries the Pod UID. The
// systemd driver replaces dashes with underscores, cgroupfs keeps them.
func findPodDir(ctx context.Context, root, podUID string) (string, error) {
	if podUID == "" {
		return "", fmt.Errorf("pod UID is required")
	}
	uid := strings.ToLower(podUID)
	names := []string{"pod" + uid, "pod" + strings.ReplaceAll(uid, "-", "_")}
	var found string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // a cgroup may vanish mid-walk
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !entry.IsDir() {
			return nil
		}
		base := strings.ToLower(entry.Name())
		for _, name := range names {
			if strings.HasSuffix(base, name) || strings.HasSuffix(base, name+".slice") {
				found = path
				return filepath.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk cgroup root: %w", err)
	}
	if found == "" {
		return "", fmt.Errorf("no cgroup v2 directory found for Pod UID %s", podUID)
	}
	return found, nil
}

func findContainerDir(podDir, containerID string) (string, error) {
	entries, err := os.ReadDir(podDir)
	if err != nil {
		return "", fmt.Errorf("read Pod cgroup: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.Contains(entry.Name(), containerID) {
			return filepath.Join(podDir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("no cgroup for container %s under %s", containerID, podDir)
}

// CgroupThreads lists every task (thread) ID in a cgroup. Scheduling policy
// is per thread, so a multi-threaded workload needs each one moved.
func CgroupThreads(path string) ([]int, error) {
	content, err := os.ReadFile(filepath.Join(path, "cgroup.threads"))
	if err != nil {
		return nil, fmt.Errorf("read cgroup threads: %w", err)
	}
	var tids []int
	for _, field := range strings.Fields(string(content)) {
		tid, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("parse thread ID %q: %w", field, err)
		}
		tids = append(tids, tid)
	}
	return tids, nil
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

// PodCgroup returns the Pod-level cgroup directory (the parent of the
// container leaves) for a Pod UID.
func (r CgroupResolver) PodCgroup(ctx context.Context, podUID string) (string, error) {
	root := r.Root
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	return findPodDir(ctx, root, podUID)
}
