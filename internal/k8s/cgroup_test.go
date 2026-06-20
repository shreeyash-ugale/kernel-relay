package k8s

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func fakeInode(path string) (uint64, error) { return uint64(len(path)), nil }

func TestCgroupResolverReturnsLeafContainerNotPodSlice(t *testing.T) {
	root := t.TempDir()
	pod := "kubepods.slice/kubepods-burstable.slice/kubepods-burstable-podf323cb4e_0a27_4ed6_b1ec_99947550422e.slice"
	mkdirs(t, root,
		pod+"/cri-containerd-0f18e9.scope", // app container
		pod+"/cri-containerd-1832ce.scope", // sandbox (pause)
		"kubepods.slice/kubepods-besteffort.slice/kubepods-besteffort-pod560f0683_cd40.slice/cri-containerd-0f18e9x.scope")
	r := CgroupResolver{Root: root, Inode: fakeInode}
	leaves, err := r.LeafCgroups(context.Background(), PodInfo{UID: "f323cb4e-0a27-4ed6-b1ec-99947550422e", ContainerIDs: []string{"0f18e9"}})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, pod, "cri-containerd-0f18e9.scope")
	if len(leaves) != 1 || leaves[0].Path != want || leaves[0].ID != uint64(len(want)) {
		t.Fatalf("leaves=%#v, want %s", leaves, want)
	}
}

func TestCgroupResolverMatchesCgroupfsLayout(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "kubepods/besteffort/pod1234-ab/c0ffee", "kubepods/besteffort/pod1234-ab/pause1")
	leaves, err := CgroupResolver{Root: root, Inode: fakeInode}.LeafCgroups(context.Background(), PodInfo{UID: "1234-AB", ContainerIDs: []string{"c0ffee"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(leaves) != 1 || filepath.Base(leaves[0].Path) != "c0ffee" {
		t.Fatalf("leaves=%#v", leaves)
	}
}

func TestCgroupResolverRequiresRunningContainer(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "kubepods/pod1234")
	if _, err := (CgroupResolver{Root: root}).LeafCgroups(context.Background(), PodInfo{UID: "1234"}); err == nil {
		t.Fatal("expected error without container IDs")
	}
	if _, err := (CgroupResolver{Root: root}).LeafCgroups(context.Background(), PodInfo{UID: "1234", ContainerIDs: []string{"gone"}}); err == nil {
		t.Fatal("expected error for a missing container cgroup")
	}
}

func TestCgroupThreadsListsEveryTask(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cgroup.threads"), []byte("10\n11\n42\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tids, err := CgroupThreads(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tids, []int{10, 11, 42}) {
		t.Fatalf("tids=%v", tids)
	}
}
