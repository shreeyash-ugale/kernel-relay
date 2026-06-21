package k8s

import "net"

// PodInfo is the subset of a Pod the agent needs.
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
