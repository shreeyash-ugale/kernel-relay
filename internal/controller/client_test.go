package controller

import "testing"

func TestClientFromKubeconfigRejectsMissingFile(t *testing.T) {
	if _, err := ClientFromKubeconfig("/definitely/missing/kubeconfig"); err == nil {
		t.Fatal("expected kubeconfig error")
	}
}
