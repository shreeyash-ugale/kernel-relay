package bpf

import (
	"encoding/binary"
	"fmt"
	"net"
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

// FlowKey is a normalized client-to-server IPv4/TCP tuple. Addresses and
// ports use wire order so its layout matches the BPF map key.
type FlowKey struct {
	SourceIP      [4]byte
	DestinationIP [4]byte
	SourcePort    uint16
	DestinationPort uint16
}

func NewFlowKey(sourceIP net.IP, sourcePort uint16, destinationIP net.IP, destinationPort uint16) (FlowKey, error) {
	source := sourceIP.To4()
	destination := destinationIP.To4()
	if source == nil || destination == nil {
		return FlowKey{}, fmt.Errorf("flow key requires IPv4 addresses")
	}
	var key FlowKey
	copy(key.SourceIP[:], source)
	copy(key.DestinationIP[:], destination)
	key.SourcePort = sourcePort
	key.DestinationPort = destinationPort
	return key, nil
}

func (k FlowKey) Bytes() []byte {
	raw := make([]byte, 12)
	copy(raw[0:4], k.SourceIP[:])
	copy(raw[4:8], k.DestinationIP[:])
	binary.BigEndian.PutUint16(raw[8:10], k.SourcePort)
	binary.BigEndian.PutUint16(raw[10:12], k.DestinationPort)
	return raw
}

// WorkerKey identifies every scheduler task in an accepted-connection worker.
type WorkerKey struct {
	CgroupID uint64
	TGID     uint32
}

func (k WorkerKey) Bytes() []byte {
	raw := make([]byte, 16)
	binary.LittleEndian.PutUint64(raw[0:8], k.CgroupID)
	binary.LittleEndian.PutUint32(raw[8:12], k.TGID)
	return raw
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
