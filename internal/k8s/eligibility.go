package k8s

const EnableAnnotation = "kernel-relay.io/enabled"

func Eligible(pod PodInfo, localNode string) bool {
	return pod.Phase == "Running" && pod.NodeName == localNode && pod.Annotations[EnableAnnotation] == "true"
}
