package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/shreeyash-ugale/scx-direct/internal/config"
	"github.com/shreeyash-ugale/scx-direct/internal/metrics"
)

// Service owns the node-local operational surfaces. Reconciliation and BPF
// attachments are injected behind adapters so they remain independently testable.
type Service struct {
	config  config.ServiceConfig
	metrics *metrics.Registry
}

func New(cfg config.ServiceConfig) (*Service, error) {
	if err := cfg.Validate(); err != nil { return nil, err }
	return &Service{config: cfg, metrics: metrics.New()}, nil
}

func (s *Service) Metrics() *metrics.Registry { return s.metrics }

func (s *Service) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil { return nil }
	listener, err := net.Listen("tcp", s.config.MetricsAddress)
	if err != nil { return err }
	server := &http.Server{Handler: s.metrics}
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		return server.Shutdown(context.Background())
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) { return nil }
		return err
	}
}
