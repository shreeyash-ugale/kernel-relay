// Package meter measures how much CPU time each CPU spends on network
// interrupt work: NIC hard IRQs plus NET_RX and NET_TX softirqs.
//
// On kernels without CONFIG_IRQ_TIME_ACCOUNTING, /proc/stat does not see this
// time, so the default source is a small BPF program.
package meter

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Sample holds cumulative network time per CPU at one moment.
type Sample struct {
	At    time.Time
	NetNS []uint64 // cumulative, index = CPU
	IRQs  []uint64 // cumulative NIC interrupts per CPU; nil when the source has no count
}

// Meter reads samples.
type Meter interface {
	Read() (Sample, error)
	Close() error
}

// Source names where network time comes from.
type Source string

const (
	SourceBPF  Source = "bpf"
	SourceProc Source = "proc"
)

// Detect returns SourceProc only when the kernel accounts IRQ time
// (CONFIG_IRQ_TIME_ACCOUNTING=y in <root>/proc/config.gz or
// <root>/boot/config-<release>). Otherwise it returns SourceBPF.
func Detect(root string) Source {
	if irqTimeAccounting(kernelConfig(root)) {
		return SourceProc
	}
	return SourceBPF
}

func kernelConfig(root string) []byte {
	if f, err := os.Open(filepath.Join(root, "proc/config.gz")); err == nil {
		defer f.Close()
		if zr, err := gzip.NewReader(f); err == nil {
			if data, err := io.ReadAll(zr); err == nil {
				return data
			}
		}
	}
	release, err := os.ReadFile(filepath.Join(root, "proc/sys/kernel/osrelease"))
	if err != nil {
		return nil
	}
	data, _ := os.ReadFile(filepath.Join(root, "boot", "config-"+strings.TrimSpace(string(release))))
	return data
}

func irqTimeAccounting(config []byte) bool {
	scanner := bufio.NewScanner(bytes.NewReader(config))
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) == "CONFIG_IRQ_TIME_ACCOUNTING=y" {
			return true
		}
	}
	return false
}

// Busy returns each CPU's network-busy fraction (0..1) between two samples.
// A counter that went backwards reads 0. When the samples differ in length,
// the shorter one decides.
func Busy(prev, cur Sample) []float64 {
	n := min(len(prev.NetNS), len(cur.NetNS))
	busy := make([]float64, n)
	elapsed := cur.At.Sub(prev.At)
	if elapsed <= 0 {
		return busy
	}
	for i := range busy {
		if cur.NetNS[i] <= prev.NetNS[i] {
			continue
		}
		busy[i] = min(float64(cur.NetNS[i]-prev.NetNS[i])/float64(elapsed.Nanoseconds()), 1)
	}
	return busy
}
