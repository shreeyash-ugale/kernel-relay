package bpf

import (
	"encoding/binary"
	"fmt"
)

const (
	HintTTLNs          = uint64(2_000_000)
	HintValueSize      = 24
	SchedulerEventSize = 40
)

type TrafficHint struct {
	CPU         uint32
	TimestampNS uint64
	Sequence    uint64
}

func DecodeTrafficHint(raw []byte) (TrafficHint, error) {
	if len(raw) != HintValueSize {
		return TrafficHint{}, fmt.Errorf("traffic hint has %d bytes, want %d", len(raw), HintValueSize)
	}
	return TrafficHint{
		CPU:         binary.LittleEndian.Uint32(raw[0:4]),
		TimestampNS: binary.LittleEndian.Uint64(raw[8:16]),
		Sequence:    binary.LittleEndian.Uint64(raw[16:24]),
	}, nil
}

func IsFresh(nowNS uint64, hint TrafficHint) bool {
	return nowNS >= hint.TimestampNS && nowNS-hint.TimestampNS <= HintTTLNs
}
