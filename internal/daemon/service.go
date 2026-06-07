package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/host"
	"github.com/shreeyash-ugale/kernel-relay/internal/metrics"
)

// Daemon owns the node-local operational surfaces. Reconciliation and BPF
// attachments are injected behind adapters so they remain independently testable.
type Daemon struct {
	config  config.DaemonConfig
	metrics *metrics.Registry
	host    *host.AttachmentManager
}

func New(cfg config.DaemonConfig) (*Daemon, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Daemon{config: cfg, metrics: metrics.New(), host: &host.AttachmentManager{Executor: host.OSCommandExecutor{}, State: schedulerState}}, nil
}

func (s *Daemon) Metrics() *metrics.Registry { return s.metrics }

func (s *Daemon) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return nil
	}
	if err := os.MkdirAll(s.config.MapRoot, 0750); err != nil {
		return err
	}
	if err := s.host.Start(ctx, host.AttachmentConfig{MapRoot: s.config.MapRoot, XDPObject: filepath.Join(s.config.AssetDir, "xdp_informant.bpf.o"), AcceptorObject: filepath.Join(s.config.AssetDir, "acceptor.bpf.o"), ConsumerObject: filepath.Join(s.config.AssetDir, "kernel_relay_consumer.bpf.o"), LoaderPath: filepath.Join(s.config.AssetDir, "kernel_relay_loader"), Interfaces: s.config.XDPInterfaces}); err != nil {
		return err
	}
	s.metrics.SetSchedulerEnabled(true)
	defer func() {
		_ = s.host.Stop(context.Background())
		s.metrics.SetSchedulerEnabled(false)
		_ = os.RemoveAll(s.config.MapRoot)
	}()
	listener, err := net.Listen("tcp", s.config.MetricsAddress)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: s.metrics}
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		return server.Shutdown(context.Background())
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func schedulerState() string {
	raw, err := os.ReadFile("/sys/kernel/sched_ext/state")
	if err != nil {
		return ""
	}
	return string(bytesTrimSpace(raw))
}
func bytesTrimSpace(raw []byte) []byte {
	for len(raw) > 0 && (raw[len(raw)-1] == '\n' || raw[len(raw)-1] == ' ') {
		raw = raw[:len(raw)-1]
	}
	return raw
}
