package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
)

const PodUIDLabel = "io.kubernetes.pod.uid"

type CommandExecutor interface {
	Run(context.Context, string, ...string) ([]byte, error)
}

type OSCommandExecutor struct{}

func (OSCommandExecutor) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return out, nil
}

// Client is a containerd CRI adapter through crictl, which speaks the
// configured CRI endpoint and returns the runtime process identity.
type ContainerdClient struct {
	Executor CommandExecutor
	Command  string
	Endpoint string
}

func (c ContainerdClient) ResolveContainerPID(ctx context.Context, podUID string) (int, error) {
	if c.Executor == nil {
		c.Executor = OSCommandExecutor{}
	}
	command := c.Command
	if command == "" {
		command = "crictl"
	}
	args := []string{}
	if c.Endpoint != "" {
		args = append(args, "--runtime-endpoint", c.Endpoint)
	}
	args = append(args, "ps", "-o", "json", "--label", PodUIDLabel+"="+podUID)
	list, err := c.Executor.Run(ctx, command, args...)
	if err != nil {
		return 0, err
	}
	var response struct {
		Containers []struct {
			ID string `json:"id"`
		} `json:"containers"`
	}
	if err := json.Unmarshal(list, &response); err != nil {
		return 0, fmt.Errorf("decode CRI container list: %w", err)
	}
	if len(response.Containers) == 0 || response.Containers[0].ID == "" {
		return 0, fmt.Errorf("no container found for Pod UID %s", podUID)
	}
	inspectArgs := []string{}
	if c.Endpoint != "" {
		inspectArgs = append(inspectArgs, "--runtime-endpoint", c.Endpoint)
	}
	inspectArgs = append(inspectArgs, "inspect", response.Containers[0].ID)
	inspect, err := c.Executor.Run(ctx, command, inspectArgs...)
	if err != nil {
		return 0, err
	}
	return containerPID(inspect)
}

func containerPID(raw []byte) (int, error) {
	var inspect struct {
		Info struct {
			PID int `json:"pid"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &inspect); err != nil {
		return 0, fmt.Errorf("decode CRI inspect: %w", err)
	}
	if inspect.Info.PID <= 0 {
		return 0, fmt.Errorf("CRI inspect did not provide a process PID")
	}
	return inspect.Info.PID, nil
}
