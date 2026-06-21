package topology

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNICNUMANode(t *testing.T) {
	for raw, want := range map[string]int{"1\n": 1, "-1\n": 0, "0": 0} {
		root := t.TempDir()
		dir := filepath.Join(root, "sys/class/net/eth0/device")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "numa_node"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := NICNUMANode(root, "eth0")
		if err != nil || got != want {
			t.Errorf("numa_node %q: got %d, %v; want %d", raw, got, err, want)
		}
	}
	if _, err := NICNUMANode(t.TempDir(), "eth0"); err == nil {
		t.Error("expected an error for a missing device")
	}
}
