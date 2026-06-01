package k8s

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type OSRunner struct{}

func (OSRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

type Pod struct {
	Name      string
	Namespace string
	UID       string
	IP        net.IP
	Phase     string
	NodeName  string
	Annotations map[string]string
}

type podJSON struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
		UID       string `json:"uid"`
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

type Client struct {
	Runner CommandRunner
}

func (c Client) GetPod(ctx context.Context, namespace, name string) (Pod, error) {
	if c.Runner == nil {
		c.Runner = OSRunner{}
	}
	out, err := c.Runner.Run(ctx, "kubectl", "-n", namespace, "get", "pod", name, "-o", "json")
	if err != nil {
		return Pod{}, err
	}
	var raw podJSON
	if err := json.Unmarshal(out, &raw); err != nil {
		return Pod{}, fmt.Errorf("decode Pod: %w", err)
	}
	return Pod{Name: raw.Metadata.Name, Namespace: raw.Metadata.Namespace, UID: raw.Metadata.UID, IP: net.ParseIP(raw.Status.PodIP), Phase: raw.Status.Phase, NodeName: raw.Spec.NodeName, Annotations: raw.Metadata.Annotations}, nil
}

func (c Client) Apply(ctx context.Context, manifest string) error {
	if c.Runner == nil {
		c.Runner = OSRunner{}
	}
	_, err := c.Runner.Run(ctx, "kubectl", "apply", "-f", manifest)
	return err
}

func (c Client) Delete(ctx context.Context, namespace, name string) error {
	if c.Runner == nil {
		c.Runner = OSRunner{}
	}
	_, err := c.Runner.Run(ctx, "kubectl", "-n", namespace, "delete", "pod", name, "--ignore-not-found=true")
	return err
}
