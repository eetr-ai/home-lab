package mcp

import "context"

func registerSecretTools(t *toolset) {
	registerSecretReads(t)
	registerSecretChanges(t)
}

func registerSecretReads(t *toolset) {
	add(t, tool[namespaceInput]{
		name:  "secrets_list",
		title: "List Secrets",
		description: "Lists a namespace's Secrets by name, type and keys. Values are never returned, by " +
			"this or any other tool. Only works in a namespace enrolled for Helm.",
		effect: reads,
		target: func(in namespaceInput) string { return in.Namespace },
		run: func(ctx context.Context, in namespaceInput) (any, error) {
			return t.api.get(ctx, "/api/kubernetes/namespaces/{namespace}/secrets", in.Namespace)
		},
	})
}
