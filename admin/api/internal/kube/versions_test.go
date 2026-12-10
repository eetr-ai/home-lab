package kube

import (
	"reflect"
	"testing"
)

func TestImageVersion(t *testing.T) {
	tests := []struct {
		name        string
		image       string
		wantName    string
		wantVersion string
	}{
		{"registry and tag", "registry.k8s.io/etcd:3.7.0-0", "etcd", "3.7.0-0"},
		{"registry path is kept past the host", "quay.io/calico/node:v3.33.1", "calico/node", "v3.33.1"},
		{"docker hub namespace is not a registry", "traefik/whoami:v1.12.0", "traefik/whoami", "v1.12.0"},
		{"docker hub library image", "redis:8.10.3", "redis", "8.10.3"},
		{"tag wins over a digest", "quay.io/calico/node:v3.33.1@sha256:0123456789abcdef0123", "calico/node", "v3.33.1"},
		{"digest alone is shortened", "ghcr.io/org/app@sha256:0123456789abcdef0123", "org/app", "sha256:0123456789ab"},
		{"a short digest is not padded", "app@sha256:abc", "app", "sha256:abc"},
		{"no tag and no digest is latest", "busybox", "busybox", "latest"},
		{"registry port is not a tag", "localhost:5000/tools/app", "tools/app", "latest"},
		{"registry port with a tag", "registry.example:5000/app:1.2", "app", "1.2"},
		{"localhost without a port is a registry", "localhost/app:dev", "app", "dev"},
		{"deep artifact registry path", "us-west1-docker.pkg.dev/project/home-lab/admin-api:1.13.0", "project/home-lab/admin-api", "1.13.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotName, gotVersion := imageVersion(tt.image)
			if gotName != tt.wantName || gotVersion != tt.wantVersion {
				t.Errorf("imageVersion(%q) = (%q, %q), want (%q, %q)",
					tt.image, gotName, gotVersion, tt.wantName, tt.wantVersion)
			}
		})
	}
}

func TestStaticPodName(t *testing.T) {
	tests := []struct {
		name   string
		labels map[string]string
		pod    string
		want   string
	}{
		{"component label names it", map[string]string{"component": "etcd"}, "etcd-cp-1", "etcd"},
		{"no label falls back to the pod", map[string]string{"tier": "control-plane"}, "custom-cp-1", "custom-cp-1"},
		{"an empty label falls back too", map[string]string{"component": ""}, "custom-cp-1", "custom-cp-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := staticPodName(tt.labels, tt.pod); got != tt.want {
				t.Errorf("staticPodName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAssembleVersions(t *testing.T) {
	// Two control planes run the same API server. The listing should report it
	// once, and should put kube-system's static pods among its other workloads
	// rather than in a block of their own.
	controlPlane := []Workload{
		{Kind: staticPodKind, Name: "kube-apiserver", Namespace: "kube-system",
			Images: []string{"registry.k8s.io/kube-apiserver:v1.37.4"}},
		{Kind: staticPodKind, Name: "kube-apiserver", Namespace: "kube-system",
			Images: []string{"registry.k8s.io/kube-apiserver:v1.37.4"}},
		{Kind: staticPodKind, Name: "etcd", Namespace: "kube-system",
			Images: []string{"registry.k8s.io/etcd:3.7.0-0"}},
	}
	workloads := []Workload{
		{Kind: "Deployment", Name: "traefik", Namespace: "platform-system",
			Images: []string{"traefik:v3.7.18"}},
		// A sidecar is its own row; the same image in an init container is not.
		{Kind: "Deployment", Name: "app", Namespace: "apps",
			Images: []string{"example/app:2.0", "example/proxy:1.1", "example/app:2.0"}},
		{Kind: "DaemonSet", Name: "kube-proxy", Namespace: "kube-system",
			Images: []string{"registry.k8s.io/kube-proxy:v1.37.4"}},
	}
	nodes := []NodeVersions{
		{Name: "worker-1", Kubelet: "v1.37.4"},
		{Name: "cp-1", Kubelet: "v1.37.4"},
	}

	got := assembleVersions("v1.37.4", nodes, controlPlane, workloads)

	if got.Kubernetes != "v1.37.4" {
		t.Errorf("Kubernetes = %q, want v1.37.4", got.Kubernetes)
	}
	if names := []string{got.Nodes[0].Name, got.Nodes[1].Name}; !reflect.DeepEqual(names, []string{"cp-1", "worker-1"}) {
		t.Errorf("nodes are not sorted by name: %v", names)
	}

	type row struct{ namespace, kind, workload, name, version string }
	want := []row{
		{"apps", "Deployment", "app", "example/app", "2.0"},
		{"apps", "Deployment", "app", "example/proxy", "1.1"},
		{"kube-system", staticPodKind, "etcd", "etcd", "3.7.0-0"},
		{"kube-system", staticPodKind, "kube-apiserver", "kube-apiserver", "v1.37.4"},
		{"kube-system", "DaemonSet", "kube-proxy", "kube-proxy", "v1.37.4"},
		{"platform-system", "Deployment", "traefik", "traefik", "v3.7.18"},
	}
	rows := make([]row, 0, len(got.Components))
	for _, c := range got.Components {
		rows = append(rows, row{c.Namespace, c.Kind, c.Workload, c.Name, c.Version})
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("components =\n%v\nwant\n%v", rows, want)
	}
}

func TestAssembleVersionsReportsEmptyListsNotNull(t *testing.T) {
	// The panel iterates both lists; a cluster with no workloads must still
	// marshal them as [] rather than null.
	got := assembleVersions("v1.37.4", []NodeVersions{}, nil, nil)
	if got.Components == nil || got.Nodes == nil {
		t.Errorf("assembleVersions returned a nil list: %+v", got)
	}
}

func TestAssembleVersionsKeepsWorkloadsOfDifferentKindsApart(t *testing.T) {
	// A Deployment and a StatefulSet may share a name and an image in one
	// namespace. They are two workloads, and both must be reported.
	workloads := []Workload{
		{Kind: "Deployment", Name: "cache", Namespace: "apps", Images: []string{"redis:8"}},
		{Kind: "StatefulSet", Name: "cache", Namespace: "apps", Images: []string{"redis:8"}},
	}
	got := assembleVersions("v1.37.4", []NodeVersions{}, nil, workloads)
	kinds := make([]string, 0, len(got.Components))
	for _, c := range got.Components {
		kinds = append(kinds, c.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{"Deployment", "StatefulSet"}) {
		t.Errorf("kinds = %v, want both workloads reported", kinds)
	}
}
