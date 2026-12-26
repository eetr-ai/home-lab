package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// secretValue is what goes under one key: a value, or a request to make one.
type secretValue struct {
	Value    string `json:"value,omitempty" jsonschema:"the value itself, for one that comes from elsewhere"`
	Generate string `json:"generate,omitempty" jsonschema:"make one instead: password, alphanumeric, hex or base64"`
	Length   int    `json:"length,omitempty" jsonschema:"for password and alphanumeric: 12 to 128, 24 by default"`
}

type secretCreateInput struct {
	Namespace string                 `json:"namespace" jsonschema:"the namespace; it must be enrolled for Helm"`
	Name      string                 `json:"name" jsonschema:"the new Secret's name"`
	Data      map[string]secretValue `json:"data" jsonschema:"what each key holds"`
}

type secretEditInput struct {
	Namespace string                 `json:"namespace" jsonschema:"the Secret's namespace"`
	Name      string                 `json:"name" jsonschema:"the Secret to edit"`
	Replace   map[string]secretValue `json:"replace,omitempty" jsonschema:"new values for keys the Secret has"`
	Add       map[string]secretValue `json:"add,omitempty" jsonschema:"keys the Secret does not have yet"`
	Remove    []string               `json:"remove,omitempty" jsonschema:"keys to take away"`
}

type secretDeleteInput struct {
	Namespace string `json:"namespace" jsonschema:"the Secret's namespace"`
	Name      string `json:"name" jsonschema:"the Secret to delete"`
	Confirm   string `json:"confirm" jsonschema:"the Secret's name again, exactly"`
}

func registerSecretChanges(t *toolset) {
	add(t, tool[secretCreateInput]{
		name:  "secrets_create",
		title: "Create a Secret",
		description: "Creates a Secret and returns its name and keys. For anything that can be random, use " +
			"generate, so the value never appears in this conversation. An existing Secret is refused; use " +
			"secrets_edit. For a database login, use the tools that create one and save it.",
		effect: adds,
		target: func(in secretCreateInput) string { return named(in.Namespace, in.Name) },
		run: func(ctx context.Context, in secretCreateInput) (any, error) {
			data, err := resolveValues(ctx, t.api, in.Data)
			if err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPut, route: secretRoute, args: []string{in.Namespace, in.Name},
				body: map[string]any{"data": data, "overwrite": false},
			})
		},
	})
	add(t, tool[secretEditInput]{
		name:  "secrets_edit",
		title: "Edit a Secret's keys",
		description: "Replaces, adds or removes keys of a Secret and leaves the rest as they are. A replaced " +
			"or removed value cannot be recovered. Whatever reads the Secret has to be restarted to see it.",
		effect: destroys,
		target: func(in secretEditInput) string { return named(in.Namespace, in.Name) },
		run: func(ctx context.Context, in secretEditInput) (any, error) {
			replace, err := resolveValues(ctx, t.api, in.Replace)
			if err != nil {
				return nil, err
			}
			create, err := resolveValues(ctx, t.api, in.Add)
			if err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPatch, route: secretRoute, args: []string{in.Namespace, in.Name},
				body: map[string]any{"replace": replace, "add": create, "remove": in.Remove},
			})
		},
	})
	add(t, tool[secretDeleteInput]{
		name:        "secrets_delete",
		title:       "Delete a Secret",
		description: "Permanently deletes a Secret. Its values cannot be recovered.",
		effect:      destroys,
		target:      func(in secretDeleteInput) string { return named(in.Namespace, in.Name) },
		confirm:     func(in secretDeleteInput) (typed, name string) { return in.Confirm, in.Name },
		run: func(ctx context.Context, in secretDeleteInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: secretRoute, args: []string{in.Namespace, in.Name},
			})
		},
	})
}

// resolveValues turns what was asked for into what to store.
//
// Exactly one of a value and a request for one. Both would leave the caller
// guessing which was kept, and it could not find out.
func resolveValues(ctx context.Context, api *backend, values map[string]secretValue) (map[string]string, error) {
	resolved := make(map[string]string, len(values))
	for key, wanted := range values {
		if (wanted.Value == "") == (wanted.Generate == "") {
			return nil, fmt.Errorf("%q needs either a value or generate, and not both", key)
		}
		if wanted.Generate == "" {
			resolved[key] = wanted.Value
			continue
		}
		length := ""
		if wanted.Length != 0 {
			length = strconv.Itoa(wanted.Length)
		}
		generated, err := generate(ctx, api, wanted.Generate, length)
		if err != nil {
			return nil, fmt.Errorf("generate %q: %w", key, err)
		}
		resolved[key] = generated
	}
	return resolved, nil
}
