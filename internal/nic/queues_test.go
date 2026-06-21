package nic

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

// fakeIRQ is one IRQ under <root>/sys/kernel/irq/<n>.
type fakeIRQ struct {
	action string
	counts string
}

// fakeRoot builds the sysfs files the package reads: dev's msi_irqs and
// /sys/kernel/irq/<n>/{actions,per_cpu_count}.
func fakeRoot(t *testing.T, dev string, irqs map[string]fakeIRQ) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for n, irq := range irqs {
		write(filepath.Join(root, "sys/class/net", dev, "device/msi_irqs", n), "msix\n")
		write(filepath.Join(root, "sys/kernel/irq", n, "actions"), irq.action+"\n")
		write(filepath.Join(root, "sys/kernel/irq", n, "per_cpu_count"), irq.counts+"\n")
	}
	return root
}

// dut mirrors the DUT's mlx5 VF: control IRQ 77, queue IRQs 78-80, 3 CPUs.
var dut = map[string]fakeIRQ{
	"77":  {"mlx5_async0@pci:0000:07:00.0", "5,0,3"},
	"78":  {"mlx5_comp0@pci:0000:07:00.0", "100,0,0"},
	"79":  {"mlx5_comp1@pci:0000:07:00.0", "0,200,1"},
	"80":  {"mlx5_comp2@pci:0000:07:00.0", "0,0,300"},
	"100": {"", "0,0,0"}, // allocated vector with no handler
}

func TestDiscoverQueuesSkipsControlIRQ(t *testing.T) {
	got, err := DiscoverQueues(fakeRoot(t, "enp7s0", dut), "enp7s0", DefaultQueuePattern)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{78, 79, 80}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDiscoverQueuesErrors(t *testing.T) {
	root := fakeRoot(t, "eth0", map[string]fakeIRQ{"77": dut["77"]})
	if _, err := DiscoverQueues(root, "eth0", DefaultQueuePattern); err == nil {
		t.Error("expected an error when no IRQ matches")
	}
	if _, err := DiscoverQueues(root, "nope0", DefaultQueuePattern); err == nil {
		t.Error("expected an error for a missing device")
	}
}

func TestQueueIRQsHonoursConfig(t *testing.T) {
	root := fakeRoot(t, "enp7s0", dut)
	got, err := QueueIRQs(root, []config.NICConfig{
		{Name: "enp7s0", QueuePattern: "comp[12]"},
		{Name: "enp8s0", IRQs: []int{120, 90}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{79, 80, 90, 120}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := QueueIRQs(root, []config.NICConfig{{Name: "enp7s0", QueuePattern: "("}}); err == nil {
		t.Error("expected an error for a bad pattern")
	}
}

func TestReadIRQCountsPerCPU(t *testing.T) {
	got, err := ReadIRQCounts(fakeRoot(t, "enp7s0", dut), []int{77, 79})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int][]uint64{77: {5, 0, 3}, 79: {0, 200, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := ReadIRQCounts(t.TempDir(), []int{81}); err == nil {
		t.Error("expected an error for a missing IRQ")
	}
}
