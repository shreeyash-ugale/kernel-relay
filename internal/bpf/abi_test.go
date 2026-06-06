package bpf

import (
	"encoding/binary"
	"net"
	"testing"
)

func TestDecodeTrafficHint(t *testing.T) {
	raw := make([]byte, HintValueSize)
	binary.LittleEndian.PutUint32(raw[0:4], 7)
	binary.LittleEndian.PutUint64(raw[8:16], 100)
	binary.LittleEndian.PutUint64(raw[16:24], 9)
	hint, err := DecodeTrafficHint(raw)
	if err != nil || hint.CPU != 7 || hint.TimestampNS != 100 || hint.Sequence != 9 {
		t.Fatalf("unexpected hint: %#v, %v", hint, err)
	}
}

func TestIsFreshUsesTwoMillisecondTTL(t *testing.T) {
	hint := TrafficHint{TimestampNS: 100}
	if !IsFresh(2_000_100, hint) || IsFresh(2_000_101, hint) {
		t.Fatal("unexpected freshness boundary")
	}
}

func TestFlowKeyUsesWireOrderForTCPTuple(t *testing.T) {
	key, err := NewFlowKey(net.ParseIP("10.42.0.7"), 43120, net.ParseIP("10.42.0.9"), 8080)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{10, 42, 0, 7, 10, 42, 0, 9, 0xa8, 0x70, 0x1f, 0x90}
	if got := key.Bytes(); string(got) != string(want) {
		t.Fatalf("flow key=%x, want %x", got, want)
	}
}

func TestWorkerKeyUsesCgroupAndTGID(t *testing.T) {
	key := WorkerKey{CgroupID: 42, TGID: 99}
	want := []byte{0x2a, 0, 0, 0, 0, 0, 0, 0, 0x63, 0, 0, 0, 0, 0, 0, 0}
	if got := key.Bytes(); string(got) != string(want) {
		t.Fatalf("worker key=%x, want %x", got, want)
	}
}
