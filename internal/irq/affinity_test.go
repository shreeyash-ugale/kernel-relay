package irq

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func affinityRoot(t *testing.T, lists map[int]string) string {
	root := t.TempDir()
	for irq, list := range lists {
		writeFile(t, filepath.Join(root, "proc/irq", itoa(irq), "smp_affinity_list"), list+"\n")
	}
	return root
}

func TestGetAffinity(t *testing.T) {
	root := affinityRoot(t, map[int]string{78: "0", 79: "1-3,8"})
	got, err := GetAffinity(root, 79)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int{1, 2, 3, 8}) {
		t.Fatalf("got %v", got)
	}
	if _, err := GetAffinity(root, 99); err == nil {
		t.Fatal("expected an error for a missing IRQ")
	}
}

func TestSaveSnapshotsEachIRQ(t *testing.T) {
	root := affinityRoot(t, map[int]string{78: "0", 79: "1"})
	snap, err := Save(root, []int{78, 79})
	if err != nil {
		t.Fatal(err)
	}
	want := Snapshot{78: {0}, 79: {1}}
	if !reflect.DeepEqual(snap, want) {
		t.Fatalf("got %v want %v", snap, want)
	}
	if _, err := Save(root, []int{78, 80}); err == nil {
		t.Fatal("expected an error when one IRQ is missing")
	}
}

func proc(t *testing.T, root, pid, comm, cmdline string) {
	writeFile(t, filepath.Join(root, "proc", pid, "comm"), comm+"\n")
	writeFile(t, filepath.Join(root, "proc", pid, "cmdline"), strings.ReplaceAll(cmdline, " ", "\x00")+"\x00")
}

func TestCheckIrqbalanceNotRunning(t *testing.T) {
	root := t.TempDir()
	proc(t, root, "1", "systemd", "/sbin/init")
	if err := CheckIrqbalance(root, []int{78, 79}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckIrqbalanceRunningWithoutBans(t *testing.T) {
	root := t.TempDir()
	proc(t, root, "1", "systemd", "/sbin/init")
	proc(t, root, "512", "irqbalance", "/usr/sbin/irqbalance --foreground")
	if err := CheckIrqbalance(root, []int{78}); err == nil {
		t.Fatal("expected an error: irqbalance would move IRQ 78")
	}
}

func TestCheckIrqbalanceBansEveryIRQ(t *testing.T) {
	root := t.TempDir()
	proc(t, root, "512", "irqbalance", "/usr/sbin/irqbalance --foreground --banirq=78 -i 79 -i80 --banirq 81")
	if err := CheckIrqbalance(root, []int{78, 79, 80, 81}); err != nil {
		t.Fatal(err)
	}
	if err := CheckIrqbalance(root, []int{78, 82}); err == nil {
		t.Fatal("expected an error: IRQ 82 is not banned")
	}
}
