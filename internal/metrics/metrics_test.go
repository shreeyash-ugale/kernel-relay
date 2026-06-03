package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistryExportsPrometheusMetrics(t *testing.T) {
	r := New()
	r.SetSchedulerEnabled(true)
	r.SetManagedPods(3)
	r.IncHint("hit")

	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, want := range []string{"kernel_relay_scheduler_enabled 1", "kernel_relay_managed_pods 3", "kernel_relay_hints_total{result=\"hit\"} 1"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}
