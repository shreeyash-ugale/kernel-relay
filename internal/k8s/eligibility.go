package k8s

const EnableAnnotation = "scx-direct.io/enabled"

func Eligible(pod Pod, localNode string) bool {
	return pod.Phase == "Running" && pod.NodeName == localNode && pod.Annotations[EnableAnnotation] == "true"
}
