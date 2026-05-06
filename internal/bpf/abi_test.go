package bpf

import (
	"encoding/binary"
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
