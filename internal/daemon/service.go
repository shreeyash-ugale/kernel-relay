// Package daemon runs the node agent. It watches the opted-in Pods on this
// node and exports metrics; the IRQ meter, sizer and CPU partition appliers
// plug into Run as they are added.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"

	"k8s.io/client-go/kubernetes"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/controller"
	"github.com/shreeyash-ugale/kernel-relay/internal/k8s"
	"github.com/shreeyash-ugale/kernel-relay/internal/metrics"
)

type Daemon struct {
	config   config.DaemonConfig
	metrics  *metrics.Registry
	registry *k8s.Registry
	// newClient builds the Kubernetes client; tests replace it.
	newClient func(path string) (kubernetes.Interface, error)
}

func New(cfg config.DaemonConfig) (*Daemon, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	d := &Daemon{config: cfg, metrics: metrics.New(), newClient: controller.ClientFromKubeconfig}
	d.registry = &k8s.Registry{
		Resolver: k8s.CgroupResolver{},
		OnChange: func(v k8s.View) { d.metrics.SetManagedPods(v.WorkloadPods()) },
	}
	return d, nil
}

func (d *Daemon) Metrics() *metrics.Registry { return d.metrics }

// Run serves metrics and runs the Pod controller until ctx ends.
func (d *Daemon) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return nil
	}
	client, err := d.newClient(d.config.Kubeconfig)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", d.config.MetricsAddress)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: d.metrics}
	errorsCh := make(chan error, 2)
	go func() { errorsCh <- server.Serve(listener) }()

	controllerCtx, stopController := context.WithCancel(ctx)
	controllerDone := make(chan struct{})
	go func() {
		defer close(controllerDone)
		pods := controller.Controller{NodeName: d.config.NodeName, Reconciler: d.registry, OnError: d.podError}
		if err := pods.Run(controllerCtx, client); err != nil && controllerCtx.Err() == nil {
			errorsCh <- fmt.Errorf("pod controller: %w", err)
		}
	}()
	defer func() {
		stopController()
		<-controllerDone
	}()

	select {
	case <-ctx.Done():
		return server.Shutdown(context.Background())
	case err := <-errorsCh:
		_ = server.Shutdown(context.Background())
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func (d *Daemon) podError(operation string, pod k8s.PodInfo, err error) {
	d.metrics.IncFailure(operation + "_pod")
	log.Printf("%s Pod %s/%s: %v", operation, pod.Namespace, pod.Name, err)
}
