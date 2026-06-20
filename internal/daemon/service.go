package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/shreeyash-ugale/kernel-relay/internal/bpf"
	"github.com/shreeyash-ugale/kernel-relay/internal/config"
	"github.com/shreeyash-ugale/kernel-relay/internal/controller"
	"github.com/shreeyash-ugale/kernel-relay/internal/host"
	"github.com/shreeyash-ugale/kernel-relay/internal/k8s"
	"github.com/shreeyash-ugale/kernel-relay/internal/metrics"
	"github.com/shreeyash-ugale/kernel-relay/internal/sched"
	"github.com/shreeyash-ugale/kernel-relay/internal/topology"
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
	cpus, err := topology.DiscoverCPUTopology("/sys/devices/system")
	if err != nil {
		return err
	}
	if err := s.host.Start(ctx, attachmentConfig(s.config, cpus)); err != nil {
		return err
	}
	s.metrics.SetSchedulerEnabled(true)
	reconciler := s.newReconciler()
	defer func() {
		// Return workload tasks to SCHED_OTHER before the scheduler goes.
		if err := reconciler.ReleaseAll(); err != nil {
			log.Printf("release managed Pods: %v", err)
		}
		_ = s.host.Stop(context.Background())
		s.metrics.SetSchedulerEnabled(false)
		_ = os.RemoveAll(s.config.MapRoot)
	}()
	listener, err := net.Listen("tcp", s.config.MetricsAddress)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: s.metrics}
	errorsCh := make(chan error, 2)
	go func() { errorsCh <- server.Serve(listener) }()

	client, err := controller.ClientFromKubeconfig(s.config.Kubeconfig)
	if err != nil {
		_ = server.Shutdown(context.Background())
		return err
	}
	controllerCtx, stopController := context.WithCancel(ctx)
	controllerDone := make(chan struct{})
	go func() {
		defer close(controllerDone)
		pods := controller.Controller{NodeName: s.config.NodeName, Reconciler: reconciler, OnError: s.podError}
		if err := pods.Run(controllerCtx, client); err != nil && controllerCtx.Err() == nil {
			errorsCh <- fmt.Errorf("Pod controller: %w", err)
		}
	}()
	defer func() {
		// Stop event delivery before ReleaseAll runs.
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

func (s *Daemon) newReconciler() *k8s.Reconciler {
	return &k8s.Reconciler{
		Resolver:        k8s.CgroupResolver{},
		Maps:            bpf.PinnedPodIPMap{Root: s.config.MapRoot},
		Policy:          sched.Setter{},
		HostIPs:         func() ([]net.IP, error) { return interfaceIPv4(s.config.XDPInterfaces) },
		OnManagedChange: s.metrics.SetManagedPods,
	}
}

func (s *Daemon) podError(operation string, pod k8s.PodInfo, err error) {
	s.metrics.IncFailure(operation + "_pod")
	log.Printf("%s Pod %s/%s: %v", operation, pod.Namespace, pod.Name, err)
}

// interfaceIPv4 returns the IPv4 addresses on the XDP interfaces. A
// hostNetwork Pod receives on these, whatever status.podIPs reports.
func interfaceIPv4(names []string) ([]net.IP, error) {
	var ips []net.IP
	for _, name := range names {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			return nil, err
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, err
		}
		for _, addr := range addrs {
			if prefix, ok := addr.(*net.IPNet); ok && prefix.IP.To4() != nil {
				ips = append(ips, prefix.IP)
			}
		}
	}
	return ips, nil
}

// attachmentConfig translates the daemon configuration into host attachment
// settings, including the values the BPF programs read from scheduler_config.
func attachmentConfig(cfg config.DaemonConfig, cpus []topology.CPU) host.AttachmentConfig {
	var flags uint32
	if cfg.HintPolicy == config.HintPolicyIdle {
		flags |= host.FlagIdleHint
	}
	policies := make([]host.CPUPolicy, 0, len(cpus))
	for _, cpu := range cpus {
		policies = append(policies, host.CPUPolicy{ID: cpu.ID, NUMANode: cpu.NUMANode, Online: cpu.Online})
	}
	return host.AttachmentConfig{
		MapRoot:              cfg.MapRoot,
		XDPObject:            filepath.Join(cfg.AssetDir, "xdp_informant.bpf.o"),
		AcceptorObject:       filepath.Join(cfg.AssetDir, "acceptor.bpf.o"),
		ConsumerObject:       filepath.Join(cfg.AssetDir, "kernel_relay_consumer.bpf.o"),
		LoaderPath:           filepath.Join(cfg.AssetDir, "kernel_relay_loader"),
		Interfaces:           cfg.XDPInterfaces,
		XDPMode:              cfg.XDPMode,
		HintTTL:              cfg.HintTTL,
		UtilizationThreshold: cfg.CPUUtilizationThreshold,
		Flags:                flags,
		CPUs:                 policies,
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
