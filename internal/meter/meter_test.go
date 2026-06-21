package meter

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectBootConfig(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "proc/sys/kernel/osrelease"), []byte("7.0.3\n"))
	write(t, filepath.Join(root, "boot/config-7.0.3"), []byte("CONFIG_X=y\n# CONFIG_IRQ_TIME_ACCOUNTING is not set\n"))
	if got := Detect(root); got != SourceBPF {
		t.Fatalf("got %s, want bpf when IRQ time accounting is off", got)
	}
	write(t, filepath.Join(root, "boot/config-7.0.3"), []byte("CONFIG_IRQ_TIME_ACCOUNTING=y\n"))
	if got := Detect(root); got != SourceProc {
		t.Fatalf("got %s, want proc when IRQ time accounting is on", got)
	}
}

func TestDetectProcConfigGz(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "proc/config.gz")
	write(t, path, nil)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	_, _ = zw.Write([]byte("CONFIG_IRQ_TIME_ACCOUNTING=y\n"))
	_ = zw.Close()
	_ = f.Close()
	if got := Detect(root); got != SourceProc {
		t.Fatalf("got %s, want proc", got)
	}
}

func TestDetectNoConfigIsBPF(t *testing.T) {
	if got := Detect(t.TempDir()); got != SourceBPF {
		t.Fatalf("got %s, want bpf", got)
	}
}

func TestBusy(t *testing.T) {
	t0 := time.Unix(100, 0)
	prev := Sample{At: t0, NetNS: []uint64{0, 1e9, 5e8, 7}}
	cur := Sample{At: t0.Add(2 * time.Second), NetNS: []uint64{1e9, 1e9 + 4e8, 9e9, 3}}
	got := Busy(prev, cur)
	want := []float64{0.5, 0.2, 1, 0} // CPU 2 clamps; CPU 3 went backwards -> 0
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if b := Busy(cur, cur); !reflect.DeepEqual(b, []float64{0, 0, 0, 0}) {
		t.Fatalf("zero elapsed: got %v", b)
	}
}

func TestBusyLengthMismatchUsesShorter(t *testing.T) {
	t0 := time.Unix(0, 0)
	got := Busy(Sample{At: t0, NetNS: []uint64{0}}, Sample{At: t0.Add(time.Second), NetNS: []uint64{5e8, 1}})
	if !reflect.DeepEqual(got, []float64{0.5}) {
		t.Fatalf("got %v", got)
	}
}

func TestProcMeterReadsIRQAndSoftirq(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "proc/stat"), []byte(
		"cpu  10 0 10 100 0 9 9 0 0 0\n"+
			"cpu0 1 0 1 50 0 3 4 0 0 0\n"+
			"cpu2 1 0 1 50 0 0 25 0 0 0\n"+
			"intr 12345\n"))
	m, err := NewProc(root)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	s, err := m.Read()
	if err != nil {
		t.Fatal(err)
	}
	// USER_HZ = 100: one tick = 10 ms. CPU 1 is absent (offline) and reads 0.
	want := []uint64{7e7, 0, 25e7}
	if !reflect.DeepEqual(s.NetNS, want) {
		t.Fatalf("got %v want %v", s.NetNS, want)
	}
	if s.At.IsZero() {
		t.Fatal("sample time not set")
	}
}
