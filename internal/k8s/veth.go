package k8s

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var podPeerPattern = regexp.MustCompile(`(?m)^\d+: eth0@if(\d+): `)
var hostLinkPattern = regexp.MustCompile(`(?m)^(\d+): ([^:@]+)@?[^:]*: `)

func DiscoverHostVeth(ctx context.Context, runner CommandExecutor, containerPID int) (string, error) {
	if runner == nil {
		runner = OSCommandExecutor{}
	}
	if containerPID <= 0 {
		return "", fmt.Errorf("container PID is required")
	}
	podLinks, err := runner.Run(ctx, "nsenter", "-t", strconv.Itoa(containerPID), "-n", "ip", "-o", "link", "show", "dev", "eth0")
	if err != nil {
		return "", err
	}
	match := podPeerPattern.FindStringSubmatch(string(podLinks))
	if len(match) != 2 {
		return "", fmt.Errorf("could not determine host peer index from Pod eth0")
	}
	peerIndex := match[1]
	hostLinks, err := runner.Run(ctx, "ip", "-o", "link", "show")
	if err != nil {
		return "", err
	}
	for _, host := range hostLinkPattern.FindAllStringSubmatch(string(hostLinks), -1) {
		if host[1] == peerIndex && strings.HasPrefix(host[2], "veth") {
			return host[2], nil
		}
	}
	return "", fmt.Errorf("no host-side veth found for peer index %s", peerIndex)
}
