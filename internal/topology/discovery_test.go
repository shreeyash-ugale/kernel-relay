package topology

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverReadsOnlineCPUsAndNUMANodes(t *testing.T) {
	root := t.TempDir()
	for _, cpu := range []string{"cpu0", "cpu1"} {
		if err := os.MkdirAll(filepath.Join(root, "cpu", cpu), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "cpu", "cpu0", "node0"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "cpu", "cpu1", "node1"), 0755); err != nil {
		t.Fatal(err)
	}
	cpus, err := DiscoverCPUTopology(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cpus) != 2 || cpus[0].NUMANode != 0 || cpus[1].NUMANode != 1 {
		t.Fatalf("cpus=%#v", cpus)
	}
	if !cpus[0].Online || !cpus[1].Online {
		t.Fatalf("CPUs without an online file must be online: %#v", cpus)
	}
}

func TestDiscoverMarksOfflineCPUs(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "cpu", "cpu3"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cpu", "cpu3", "online"), []byte("0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cpus, err := DiscoverCPUTopology(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cpus) != 1 || cpus[0].Online {
		t.Fatalf("cpus=%#v", cpus)
	}
}
