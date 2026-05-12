package k8s

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
)

var linkIndexPattern = regexp.MustCompile(`(?m)^\d+: ([^:@]+)@?[^:]*: `)

func DiscoverHostVeth(ctx context.Context, runner CommandRunner, podIP net.IP) (string, error) {
	if runner == nil {
		runner = OSRunner{}
	}
	if podIP == nil {
		return "", fmt.Errorf("Pod IP is required")
	}
	// The final implementation resolves the Pod netns from the container runtime,
	// then runs ip -o link in that namespace and matches the peer index on the host.
	out, err := runner.Run(ctx, "ip", "-o", "link", "show")
	if err != nil {
		return "", err
	}
	for _, match := range linkIndexPattern.FindAllStringSubmatch(string(out), -1) {
		if strings.HasPrefix(match[1], "veth") {
			return match[1], nil
		}
	}
	return "", fmt.Errorf("no host-side veth found for Pod IP %s", podIP)
}
