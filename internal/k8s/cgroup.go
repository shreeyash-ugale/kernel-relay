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

// LeafCgroup is one container's cgroup-v2 directory. sched_ext and the TCP
// acceptor see a task's leaf cgroup, so its inode is the ID the BPF maps use.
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
		return nil, fmt.Errorf("Pod %s/%s has no running containers", pod.Namespace, pod.Name)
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
		return "", fmt.Errorf("Pod UID is required")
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

// ResolveProcessCgroupID returns the unified cgroup-v2 ID of the leaf cgroup
// that contains a workload process. sched_ext uses this identity for tasks;
// the parent Pod slice inode must not be used for scheduler hint lookup.
func ResolveProcessCgroupID(pid int) (uint64, error) {
	if pid <= 0 {
		return 0, fmt.Errorf("process PID is required")
	}
	content, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return 0, fmt.Errorf("read process cgroup: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) == 3 && parts[0] == "0" && parts[1] == "" {
			return inodeCgroupID(filepath.Join("/sys/fs/cgroup", parts[2]))
		}
	}
	return 0, fmt.Errorf("no unified cgroup-v2 entry found for PID %d", pid)
}
