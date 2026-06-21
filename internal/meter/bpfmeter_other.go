//go:build !linux

package meter

import (
	"errors"
	"time"
)

// BPFMeter is only available on Linux.
type BPFMeter struct{}

// ProgStat is one meter program's run count and total run time.
type ProgStat struct {
	RunCount uint64
	RunTime  time.Duration
}

var errNotLinux = errors.New("the BPF meter needs Linux")

func NewBPF(string, []int, time.Duration) (*BPFMeter, error) { return nil, errNotLinux }
func (m *BPFMeter) Read() (Sample, error)                    { return Sample{}, errNotLinux }
func (m *BPFMeter) Stats() (map[string]ProgStat, error)      { return nil, errNotLinux }
func (m *BPFMeter) Close() error                             { return nil }
