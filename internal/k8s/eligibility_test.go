package k8s

import "testing"

func TestEligibleRequiresReadyLocalAnnotatedPod(t *testing.T) {
	eligible := PodInfo{Phase: "Running", NodeName: "node-a", Annotations: map[string]string{EnableAnnotation: "true"}}
	if !Eligible(eligible, "node-a") {
		t.Fatal("expected eligible Pod")
	}
	for _, pod := range []PodInfo{
		{Phase: "Pending", NodeName: "node-a", Annotations: eligible.Annotations},
		{Phase: "Running", NodeName: "node-b", Annotations: eligible.Annotations},
		{Phase: "Running", NodeName: "node-a"},
	} {
		if Eligible(pod, "node-a") {
			t.Fatalf("unexpected eligibility: %#v", pod)
		}
	}
}
