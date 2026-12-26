package mcp

import (
	"context"
	"encoding/json"
)

type namespaceInput struct {
	Namespace string `json:"namespace" jsonschema:"the namespace's name"`
}

// namespaceStatus is what is in a namespace and what has been happening to it.
type namespaceStatus struct {
	Namespace json.RawMessage `json:"namespace"`
	Workloads json.RawMessage `json:"workloads"`
	Pods      json.RawMessage `json:"pods"`
	Events    json.RawMessage `json:"events"`
}

func registerNamespaceTools(t *toolset) {
	registerNamespaceReads(t)
	registerNamespaceChanges(t)
}

func registerNamespaceReads(t *toolset) {
	add(t, tool[noInput]{
		name:  "namespaces_list",
		title: "List namespaces",
		description: "Lists every namespace, whether it is protected, and whether Secrets and Helm " +
			"releases can be written to it (helmManaged).",
		effect: reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/kubernetes/namespaces")
		},
	})
	add(t, tool[namespaceInput]{
		name:  "namespaces_get_status",
		title: "Read a namespace's status",
		description: "Reports a namespace's workloads, pods and recent events. The events are where the " +
			"reason for a stuck pod is.",
		effect: reads,
		target: func(in namespaceInput) string { return in.Namespace },
		run: func(ctx context.Context, in namespaceInput) (any, error) {
			return readNamespaceStatus(ctx, t.api, in.Namespace)
		},
	})
}

func readNamespaceStatus(ctx context.Context, api *backend, namespace string) (namespaceStatus, error) {
	var status namespaceStatus
	for _, part := range []struct {
		route string
		into  *json.RawMessage
	}{
		{"/api/kubernetes/namespaces/{namespace}", &status.Namespace},
		{"/api/kubernetes/namespaces/{namespace}/workloads", &status.Workloads},
		{"/api/kubernetes/namespaces/{namespace}/pods", &status.Pods},
		{"/api/kubernetes/namespaces/{namespace}/events", &status.Events},
	} {
		read, err := api.get(ctx, part.route, namespace)
		if err != nil {
			return namespaceStatus{}, err
		}
		*part.into = read
	}
	return status, nil
}
