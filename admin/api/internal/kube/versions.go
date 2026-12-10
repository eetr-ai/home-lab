package kube

import (
	"context"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// controlPlaneSelector finds kubeadm's static control-plane pods. They are not
// owned by any Deployment or DaemonSet, so a workload listing never sees the API
// server, etcd, the scheduler, or the controller manager.
const controlPlaneSelector = "tier=control-plane"

// staticPodKind labels a component read from a static pod rather than from a
// controller, so the panel does not offer to open it as a workload.
const staticPodKind = "StaticPod"

// ReadVersions reports what the cluster runs, read off the cluster itself.
//
// Nothing here comes from the repository's pins: the point is to show what is
// actually deployed, which is what drifts when an upgrade half-finishes or a
// chart is bumped by hand. The assembly is in assembleVersions, which takes what
// was read rather than reading it, so it has tests without a cluster.
func (r *Repository) ReadVersions(ctx context.Context) (Versions, error) {
	server, err := r.client.Discovery().ServerVersion()
	if err != nil {
		return Versions{}, translate(err, "read the server version")
	}

	nodes, err := r.client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return Versions{}, translate(err, "list nodes")
	}

	staticPods, err := r.client.CoreV1().Pods(metav1.NamespaceSystem).List(ctx,
		metav1.ListOptions{LabelSelector: controlPlaneSelector})
	if err != nil {
		return Versions{}, translate(err, "list control-plane pods")
	}

	workloads, err := r.ListWorkloads(ctx, metav1.NamespaceAll)
	if err != nil {
		return Versions{}, err
	}

	nodeVersions := make([]NodeVersions, 0, len(nodes.Items))
	for i := range nodes.Items {
		nodeVersions = append(nodeVersions, nodeVersionsOf(&nodes.Items[i]))
	}

	controlPlane := make([]Workload, 0, len(staticPods.Items))
	for i := range staticPods.Items {
		controlPlane = append(controlPlane, staticPodWorkload(&staticPods.Items[i]))
	}

	return assembleVersions(server.GitVersion, nodeVersions, controlPlane, workloads), nil
}

// nodeVersionsOf reads the versions a node reports about itself.
func nodeVersionsOf(node *corev1.Node) NodeVersions {
	info := node.Status.NodeInfo
	return NodeVersions{
		Name:             node.Name,
		Kubelet:          info.KubeletVersion,
		ContainerRuntime: info.ContainerRuntimeVersion,
		Kernel:           info.KernelVersion,
		OS:               info.OSImage,
	}
}

// staticPodWorkload presents a static control-plane pod as a workload.
//
// It is named by its component label rather than by the pod, because kubeadm
// names the pod after the node it runs on: with two control planes there would
// be two rows for one API server that differ only by the suffix.
func staticPodWorkload(pod *corev1.Pod) Workload {
	images := make([]string, 0, len(pod.Spec.Containers))
	for i := range pod.Spec.Containers {
		images = append(images, pod.Spec.Containers[i].Image)
	}
	return Workload{
		Kind:      staticPodKind,
		Name:      staticPodName(pod.Labels, pod.Name),
		Namespace: pod.Namespace,
		Images:    images,
	}
}

// staticPodName is the component a static pod runs, or the pod's own name when
// it carries no component label.
func staticPodName(labels map[string]string, podName string) string {
	if component := labels["component"]; component != "" {
		return component
	}
	return podName
}

// assembleVersions puts what was read into the reported shape.
//
// Components are one row per distinct image a workload runs, so a pod with a
// sidecar reports both, and a component that runs on several nodes reports once.
// They are sorted by namespace and then by workload, which is what lets the
// panel group them without sorting again.
func assembleVersions(
	server string, nodes []NodeVersions, controlPlane, workloads []Workload,
) Versions {
	sort.Slice(nodes, func(a, b int) bool { return nodes[a].Name < nodes[b].Name })

	// Kind is part of the key: a Deployment and a StatefulSet may share a name in
	// one namespace, and they are two workloads.
	seen := map[[4]string]bool{}
	components := []ComponentVersion{}
	for _, source := range [][]Workload{controlPlane, workloads} {
		for _, workload := range source {
			for _, image := range workload.Images {
				key := [4]string{workload.Namespace, workload.Kind, workload.Name, image}
				if seen[key] {
					continue
				}
				seen[key] = true
				name, version := imageVersion(image)
				components = append(components, ComponentVersion{
					Namespace: workload.Namespace,
					Kind:      workload.Kind,
					Workload:  workload.Name,
					Name:      name,
					Version:   version,
					Image:     image,
				})
			}
		}
	}

	sort.SliceStable(components, func(a, b int) bool {
		left, right := components[a], components[b]
		if left.Namespace != right.Namespace {
			return left.Namespace < right.Namespace
		}
		if left.Workload != right.Workload {
			return left.Workload < right.Workload
		}
		return left.Name < right.Name
	})

	return Versions{Kubernetes: server, Nodes: nodes, Components: components}
}

// digestDisplayLength is how much of a digest stands in for a version when an
// image is pinned by digest alone. Twelve hex characters is what container
// tooling prints as a short ID.
const digestDisplayLength = 12

// imageVersion splits an image reference into what it is and which version.
//
// The name drops the registry, because "registry.k8s.io/etcd" and "etcd" are the
// same component to someone reading a dashboard, but keeps the rest of the path:
// "calico/node" says more than "node". The version is the tag; an image pinned
// only by digest reports a short digest; an image with neither is "latest",
// which is what the runtime pulled for it.
func imageVersion(image string) (name, version string) {
	reference, digest, _ := strings.Cut(image, "@")

	// A colon after the last slash is a tag. One before it is a registry port.
	tag := ""
	if colon := strings.LastIndex(reference, ":"); colon > strings.LastIndex(reference, "/") {
		reference, tag = reference[:colon], reference[colon+1:]
	}

	name = reference
	if first, rest, found := strings.Cut(reference, "/"); found && isRegistry(first) {
		name = rest
	}

	switch {
	case tag != "":
		version = tag
	case digest != "":
		algorithm, hex, _ := strings.Cut(digest, ":")
		if len(hex) > digestDisplayLength {
			hex = hex[:digestDisplayLength]
		}
		version = algorithm + ":" + hex
	default:
		version = "latest"
	}
	return name, version
}

// isRegistry reports whether the first path segment of an image names a
// registry host rather than a Docker Hub namespace. It is the rule the container
// runtimes use: a host has a dot or a port, or is localhost.
func isRegistry(segment string) bool {
	return strings.ContainsAny(segment, ".:") || segment == "localhost"
}
