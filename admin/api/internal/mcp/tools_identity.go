package mcp

import "context"

type noInput struct{}

func registerIdentityTools(t *toolset) {
	add(t, tool[noInput]{
		name:        "whoami",
		title:       "Who am I",
		description: "Reports the person this connection acts as.",
		effect:      reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/whoami")
		},
	})
}
