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
}
