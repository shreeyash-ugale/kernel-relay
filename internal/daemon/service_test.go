package daemon

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/shreeyash-ugale/kernel-relay/internal/config"
)

func testConfig() config.DaemonConfig {
	cfg := config.DefaultDaemonConfig()
	cfg.NodeName = "worker-a"
	cfg.NICs = []config.NICConfig{{Name: "eth0"}}
	cfg.MetricsAddress = "127.0.0.1:0"
	return cfg
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	if _, err := New(config.DaemonConfig{}); err == nil {
		t.Fatal("expected configuration error")
	}
}

func TestRunStopsWhenContextCancelled(t *testing.T) {
	d, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Run(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestRunReturnsKubeconfigError(t *testing.T) {
	d, err := New(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	d.newClient = func(string) (kubernetes.Interface, error) { return nil, errors.New("no kubeconfig") }
	if err := d.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "no kubeconfig") {
		t.Fatalf("err=%v", err)
	}
}

func TestRunServesMetricsUntilCancelled(t *testing.T) {
	cfg := testConfig()
	cfg.MetricsAddress = "127.0.0.1:19464"
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d.newClient = func(string) (kubernetes.Interface, error) { return fake.NewSimpleClientset(), nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()

	var body string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + cfg.MetricsAddress + "/metrics")
		if err == nil {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			body = string(raw)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(body, "kernel_relay_managed_pods 0") {
		t.Fatalf("metrics body=%q", body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
