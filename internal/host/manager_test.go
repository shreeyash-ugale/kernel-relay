package host

import (
	"context"
	"testing"
)

type fakeProcess struct{ stopped bool }

func (p *fakeProcess) Stop(context.Context) error { p.stopped = true; return nil }

type fakeRunner struct {
	commands [][]string
	process  *fakeProcess
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.commands = append(r.commands, append([]string{name}, args...))
	return nil, nil
}
func (r *fakeRunner) Start(_ context.Context, _ string, _ ...string) (Process, error) {
	return r.process, nil
}

func TestManagerStopsInReverseAttachmentOrder(t *testing.T) {
	p := &fakeProcess{}
	r := &fakeRunner{process: p}
	m := AttachmentManager{Executor: r, State: func() string { return "enabled" }}
	if err := m.Start(context.Background(), AttachmentConfig{MapRoot: "/maps", XDPObject: "xdp.o", ConsumerObject: "scx.o", LoaderPath: "loader", Interfaces: []string{"eth0", "eth1"}}); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !p.stopped {
		t.Fatal("loader was not stopped")
	}
	if len(r.commands) != 5 {
		t.Fatalf("commands=%v", r.commands)
	}
	if got := r.commands[4]; got[len(got)-1] != "eth0" {
		t.Fatalf("detach order=%v", got)
	}
}

func TestManagerLoadsAcceptorWithPinnedMaps(t *testing.T) {
	r := &fakeRunner{process: &fakeProcess{}}
	m := AttachmentManager{Executor: r, State: func() string { return "enabled" }}
	if err := m.Start(context.Background(), AttachmentConfig{
		MapRoot: "/maps", XDPObject: "xdp.o", AcceptorObject: "acceptor.o",
		ConsumerObject: "scx.o", LoaderPath: "loader",
	}); err != nil {
		t.Fatal(err)
	}
	if len(r.commands) < 2 || r.commands[1][0] != "bpftool" || r.commands[1][3] != "acceptor.o" {
		t.Fatalf("acceptor was not loaded: %v", r.commands)
	}
}

func TestManagerAttachesSockOpsToLeafCgroup(t *testing.T) {
	r := &fakeRunner{process: &fakeProcess{}}
	m := AttachmentManager{Executor: r, State: func() string { return "enabled" }}
	if err := m.AttachSockOps(context.Background(), "/maps/sockops/kernel_relay_sockops", "/sys/fs/cgroup/pod"); err != nil {
		t.Fatal(err)
	}
	if got := r.commands[0]; got[0] != "bpftool" || got[2] != "attach" || got[3] != "/sys/fs/cgroup/pod" || got[4] != "cgroup_sock_ops" {
		t.Fatalf("unexpected command: %v", got)
	}
}
