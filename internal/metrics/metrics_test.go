package metrics

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistryExportsPrometheusMetrics(t *testing.T) {
	r := New()
	r.SetManagedPods(3)

	response := httptest.NewRecorder()
	r.ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	body := response.Body.String()
	for _, want := range []string{"kernel_relay_managed_pods 3"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}
