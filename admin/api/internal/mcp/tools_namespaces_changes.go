package mcp

import (
	"context"
	"net/http"
	"net/url"
)

const (
	namespaceRoute = "/api/kubernetes/namespaces/{namespace}"
	enrolmentRoute = namespaceRoute + "/helm-enrolment"
)

type namespaceDeleteInput struct {
	Namespace string `json:"namespace" jsonschema:"the namespace to delete"`
	Confirm   string `json:"confirm" jsonschema:"the namespace's name again, exactly"`
	Force     bool   `json:"force,omitempty" jsonschema:"delete it even though workloads still run in it"`
}

type namespaceRevokeInput struct {
	Namespace string `json:"namespace" jsonschema:"the namespace to stop managing"`
	Confirm   string `json:"confirm" jsonschema:"the namespace's name again, exactly"`
}

func registerNamespaceChanges(t *toolset) {
	add(t, tool[namespaceInput]{
		name:        "namespaces_create",
		title:       "Create a namespace",
		description: "Creates a namespace and enrols it, so Secrets and Helm releases can be written to it.",
		effect:      adds,
		target:      func(in namespaceInput) string { return in.Namespace },
		run: func(ctx context.Context, in namespaceInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: "/api/kubernetes/namespaces",
				body: map[string]any{fieldName: in.Namespace},
			})
		},
	})
	add(t, tool[namespaceInput]{
		name:  "namespaces_enrol_helm",
		title: "Enrol a namespace for Helm",
		description: "Lets the panel write Secrets and Helm releases to an existing namespace, or repairs " +
			"that access.",
		effect: adds,
		target: func(in namespaceInput) string { return in.Namespace },
		run: func(ctx context.Context, in namespaceInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: enrolmentRoute, args: []string{in.Namespace},
			})
		},
	})
	add(t, tool[namespaceRevokeInput]{
		name:  "namespaces_revoke_helm",
		title: "Stop managing a namespace",
		description: "Takes away the panel's access to a namespace. What is installed there keeps running " +
			"and can no longer be managed from here.",
		effect:  destroys,
		target:  func(in namespaceRevokeInput) string { return in.Namespace },
		confirm: func(in namespaceRevokeInput) (typed, name string) { return in.Confirm, in.Namespace },
		run: func(ctx context.Context, in namespaceRevokeInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: enrolmentRoute, args: []string{in.Namespace},
			})
		},
	})
	add(t, tool[namespaceDeleteInput]{
		name:  "namespaces_delete",
		title: "Delete a namespace",
		description: "Permanently deletes a namespace and everything in it, Secrets and volumes included. " +
			"Refused while workloads run there, unless force is set. Ask the person before setting force.",
		effect:  destroys,
		target:  func(in namespaceDeleteInput) string { return in.Namespace },
		confirm: func(in namespaceDeleteInput) (typed, name string) { return in.Confirm, in.Namespace },
		run: func(ctx context.Context, in namespaceDeleteInput) (any, error) {
			req := request{method: http.MethodDelete, route: namespaceRoute, args: []string{in.Namespace}}
			if in.Force {
				req.query = url.Values{"force": {"true"}}
			}
			return t.api.send(ctx, req)
		},
	})
}
