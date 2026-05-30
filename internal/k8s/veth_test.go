package k8s

import (
	"context"
	"fmt"
	"testing"
)

type scriptedRunner struct {
	outputs [][]byte
	index   int
}

func (r *scriptedRunner) Run(context.Context, string, ...string) ([]byte, error) {
	if r.index >= len(r.outputs) {
		return nil, fmt.Errorf("unexpected command")
	}
	out := r.outputs[r.index]
	r.index++
	return out, nil
}

func TestDiscoverHostVethUsesPeerIndex(t *testing.T) {
	runner := &scriptedRunner{outputs: [][]byte{
		[]byte("2: eth0@if9: <BROADCAST,UP> mtu 8950\n"),
		[]byte("8: vethwrong@if2: <UP>\n9: vethright@if2: <UP>\n"),
	}}
	name, err := DiscoverHostVeth(context.Background(), runner, 14116)
	if err != nil || name != "vethright" {
		t.Fatalf("got %q, %v", name, err)
	}
}
