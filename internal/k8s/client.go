package k8s

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
)

type CommandExecutor interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type OSCommandExecutor struct{}

func (OSCommandExecutor) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

type PodInfo struct {
	Name        string
	Namespace   string
	UID         string
	IP          net.IP
	Phase       string
	NodeName    string
	Annotations map[string]string
	// PodIPs lists every address in status.podIPs; IP is the first one.
	PodIPs      []net.IP
	HostNetwork bool
	// ContainerIDs are the runtime IDs (without the "containerd://" scheme)
	// of the Pod's running app containers.
	ContainerIDs []string
}

type podJSON struct {
	Metadata struct {
		Name        string            `json:"name"`
		Namespace   string            `json:"namespace"`
		UID         string            `json:"uid"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		NodeName string `json:"nodeName"`
	} `json:"spec"`
	Status struct {
		PodIP string `json:"podIP"`
		Phase string `json:"phase"`
	} `json:"status"`
}

type KubectlClient struct {
	Executor CommandExecutor
}

func (c KubectlClient) GetPod(ctx context.Context, namespace, name string) (PodInfo, error) {
	if c.Executor == nil {
		c.Executor = OSCommandExecutor{}
	}
	out, err := c.Executor.Run(ctx, "kubectl", "-n", namespace, "get", "pod", name, "-o", "json")
	if err != nil {
		return PodInfo{}, err
	}
	var raw podJSON
	if err := json.Unmarshal(out, &raw); err != nil {
		return PodInfo{}, fmt.Errorf("decode Pod: %w", err)
	}
	return PodInfo{Name: raw.Metadata.Name, Namespace: raw.Metadata.Namespace, UID: raw.Metadata.UID, IP: net.ParseIP(raw.Status.PodIP), Phase: raw.Status.Phase, NodeName: raw.Spec.NodeName, Annotations: raw.Metadata.Annotations}, nil
}

func (c KubectlClient) Apply(ctx context.Context, manifest string) error {
	if c.Executor == nil {
		c.Executor = OSCommandExecutor{}
	}
	_, err := c.Executor.Run(ctx, "kubectl", "apply", "-f", manifest)
	return err
}

func (c KubectlClient) Delete(ctx context.Context, namespace, name string) error {
	if c.Executor == nil {
		c.Executor = OSCommandExecutor{}
	}
	_, err := c.Executor.Run(ctx, "kubectl", "-n", namespace, "delete", "pod", name, "--ignore-not-found=true")
	return err
}
