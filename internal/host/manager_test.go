package host

import (
	"context"
	"strings"
	"testing"
	"time"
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
	// loadall, scheduler_config, attach eth0, attach eth1, detach eth1, detach eth0
	if len(r.commands) != 6 {
		t.Fatalf("commands=%v", r.commands)
	}
	if got := r.commands[5]; got[len(got)-1] != "eth0" {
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

func TestManagerAttachesNativeXDPAndDetachesSameMode(t *testing.T) {
	r := &fakeRunner{process: &fakeProcess{}}
	m := AttachmentManager{Executor: r, State: func() string { return "enabled" }}
	if err := m.Start(context.Background(), AttachmentConfig{MapRoot: "/maps", XDPObject: "xdp.o", ConsumerObject: "scx.o", LoaderPath: "loader", Interfaces: []string{"eth0"}, XDPMode: XDPModeNative}); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	attach, detach := r.commands[len(r.commands)-2], r.commands[len(r.commands)-1]
	if attach[3] != "xdpdrv" || detach[3] != "xdpdrv" {
		t.Fatalf("attach=%v detach=%v", attach, detach)
	}
}

func TestManagerRejectsUnknownXDPMode(t *testing.T) {
	m := AttachmentManager{Executor: &fakeRunner{process: &fakeProcess{}}, State: func() string { return "enabled" }}
	if err := m.Start(context.Background(), AttachmentConfig{XDPMode: "offload"}); err == nil {
		t.Fatal("expected an XDP mode error")
	}
}

func TestManagerSeedsSchedulerConfigAndCPUPolicy(t *testing.T) {
	r := &fakeRunner{process: &fakeProcess{}}
	m := AttachmentManager{Executor: r, State: func() string { return "enabled" }}
	err := m.Start(context.Background(), AttachmentConfig{
		MapRoot: "/maps", XDPObject: "xdp.o", ConsumerObject: "scx.o", LoaderPath: "loader",
		HintTTL: 2 * time.Millisecond, UtilizationThreshold: 80, Flags: FlagIdleHint,
		CPUs: []CPUPolicy{{ID: 1, NUMANode: 0, Online: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	config := strings.Join(r.commands[1], " ")
	// Threshold 80, flags 2, TTL 2,000,000 ns (0x1e8480), all little endian.
	want := "scheduler_config key hex 00 00 00 00 value hex 50 00 00 00 02 00 00 00 80 84 1e 00 00 00 00 00"
	if !strings.HasSuffix(config, want) {
		t.Fatalf("scheduler_config command=%q", config)
	}
	cpu := strings.Join(r.commands[2], " ")
	if !strings.HasSuffix(cpu, "cpu_policy key hex 01 00 00 00 value hex 00 00 00 00 00 00 00 00 01 00 00 00 00 00 00 00") {
		t.Fatalf("cpu_policy command=%q", cpu)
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
