package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	mongoDatabaseRoute = "/api/mongo/databases/{database}"
	mongoUserRoute     = mongoDatabaseRoute + "/users/{user}"
)

type mongoCreateDatabaseInput struct {
	Name       string `json:"name" jsonschema:"the new database's name"`
	Collection string `json:"collection" jsonschema:"its first collection, which is what makes it exist"`
}

type mongoCollectionInput struct {
	Database   string `json:"database" jsonschema:"the existing database"`
	Collection string `json:"collection" jsonschema:"the new collection's name"`
}

// mongoRole is one grant, in the API's own terms.
type mongoRole struct {
	Name     string `json:"name" jsonschema:"the role, such as readWrite, read or dbOwner"`
	Database string `json:"database,omitempty" jsonschema:"the database it applies to, the user's own by default"`
}

type mongoCreateUserInput struct {
	Database   string           `json:"database" jsonschema:"the database the user belongs to and authenticates against"`
	User       string           `json:"user" jsonschema:"the new user's name"`
	Roles      []mongoRole      `json:"roles" jsonschema:"what the user may do; at least one"`
	Credential credentialSecret `json:"credential" jsonschema:"where to save the generated password"`
}

type mongoSetRolesInput struct {
	Database string      `json:"database" jsonschema:"the database the user belongs to"`
	User     string      `json:"user" jsonschema:"the user to change"`
	Roles    []mongoRole `json:"roles" jsonschema:"every role the user should have; any not listed is taken away"`
}

type mongoRotateInput struct {
	Database   string           `json:"database" jsonschema:"the database the user belongs to"`
	User       string           `json:"user" jsonschema:"the user whose password to replace"`
	Credential credentialSecret `json:"credential" jsonschema:"the Secret to save it to, created if missing"`
}

type mongoDropDatabaseInput struct {
	Database string `json:"database" jsonschema:"the database to drop"`
	Confirm  string `json:"confirm" jsonschema:"the database's name again, exactly"`
}

type mongoDropCollectionInput struct {
	Database   string `json:"database" jsonschema:"the database it is in"`
	Collection string `json:"collection" jsonschema:"the collection to drop"`
	Confirm    string `json:"confirm" jsonschema:"the collection's name again, exactly"`
}

type mongoDropUserInput struct {
	Database string `json:"database" jsonschema:"the database the user belongs to"`
	User     string `json:"user" jsonschema:"the user to drop"`
	Confirm  string `json:"confirm" jsonschema:"the user's name again, exactly"`
}

func registerMongoDatabaseChanges(t *toolset) {
	add(t, tool[mongoCreateDatabaseInput]{
		name:        "mongo_create_database",
		title:       "Create a MongoDB database",
		description: "Creates a database by creating its first collection.",
		effect:      adds,
		target:      func(in mongoCreateDatabaseInput) string { return in.Name },
		run: func(ctx context.Context, in mongoCreateDatabaseInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: "/api/mongo/databases",
				body: map[string]any{fieldName: in.Name, "collection": in.Collection},
			})
		},
	})
	add(t, tool[mongoCollectionInput]{
		name:        "mongo_create_collection",
		title:       "Create a MongoDB collection",
		description: "Creates an empty collection in a database.",
		effect:      adds,
		target:      func(in mongoCollectionInput) string { return named(in.Database, in.Collection) },
		run: func(ctx context.Context, in mongoCollectionInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPost, route: mongoDatabaseRoute + "/collections",
				args: []string{in.Database}, body: map[string]any{fieldName: in.Collection},
			})
		},
	})
}

func registerMongoUserChanges(t *toolset) {
	add(t, tool[mongoCreateUserInput]{
		name:  "mongo_create_user",
		title: "Create a MongoDB user",
		description: "Creates a user. A password is generated on the server and saved to a new Kubernetes " +
			"Secret, and only the Secret's name and keys are returned.",
		effect: adds,
		target: func(in mongoCreateUserInput) string { return named(in.Database, in.User) },
		run: func(ctx context.Context, in mongoCreateUserInput) (any, error) {
			return createMongoUser(ctx, t.api, in)
		},
	})
	add(t, tool[mongoSetRolesInput]{
		name:        "mongo_set_roles",
		title:       "Set a MongoDB user's roles",
		description: "Replaces the whole set of roles a user has. Its password is unchanged.",
		effect:      adds,
		target:      func(in mongoSetRolesInput) string { return named(in.Database, in.User) },
		run: func(ctx context.Context, in mongoSetRolesInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodPut, route: mongoUserRoute, args: []string{in.Database, in.User},
				body: map[string]any{fieldRoles: in.Roles},
			})
		},
	})
	add(t, tool[mongoRotateInput]{
		name:  "mongo_rotate_password",
		title: "Rotate a MongoDB user's password",
		description: "Replaces a user's password with a generated one and saves it to a Kubernetes Secret, " +
			"changing only the credential's keys if the Secret exists. The old password stops working at " +
			"once, so whatever reads the Secret has to be restarted or redeployed.",
		effect: destroys,
		target: func(in mongoRotateInput) string { return named(in.Database, in.User) },
		run: func(ctx context.Context, in mongoRotateInput) (any, error) {
			return rotateMongoPassword(ctx, t.api, in)
		},
	})
}

func registerMongoRemovals(t *toolset) {
	add(t, tool[mongoDropDatabaseInput]{
		name:        "mongo_drop_database",
		title:       "Drop a MongoDB database",
		description: "Permanently deletes a database and everything in it. This cannot be undone.",
		effect:      destroys,
		target:      func(in mongoDropDatabaseInput) string { return in.Database },
		confirm:     func(in mongoDropDatabaseInput) (typed, name string) { return in.Confirm, in.Database },
		run: func(ctx context.Context, in mongoDropDatabaseInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: mongoDatabaseRoute, args: []string{in.Database},
			})
		},
	})
	add(t, tool[mongoDropCollectionInput]{
		name:        "mongo_drop_collection",
		title:       "Drop a MongoDB collection",
		description: "Permanently deletes a collection and its documents. This cannot be undone.",
		effect:      destroys,
		target:      func(in mongoDropCollectionInput) string { return named(in.Database, in.Collection) },
		confirm:     func(in mongoDropCollectionInput) (typed, name string) { return in.Confirm, in.Collection },
		run: func(ctx context.Context, in mongoDropCollectionInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: mongoDatabaseRoute + "/collections/{collection}",
				args: []string{in.Database, in.Collection},
			})
		},
	})
	add(t, tool[mongoDropUserInput]{
		name:        "mongo_drop_user",
		title:       "Drop a MongoDB user",
		description: "Permanently deletes a user. A Secret holding its password is left alone.",
		effect:      destroys,
		target:      func(in mongoDropUserInput) string { return named(in.Database, in.User) },
		confirm:     func(in mongoDropUserInput) (typed, name string) { return in.Confirm, in.User },
		run: func(ctx context.Context, in mongoDropUserInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: mongoUserRoute, args: []string{in.Database, in.User},
			})
		},
	})
}

func createMongoUser(ctx context.Context, api *backend, in mongoCreateUserInput) (any, error) {
	p, err := planNew(ctx, api, in.Credential, login{user: in.User, database: in.Database})
	if err != nil {
		return nil, err
	}
	return issue(ctx, api, p, func(ctx context.Context, password string) (json.RawMessage, error) {
		return api.send(ctx, request{
			method: http.MethodPost, route: mongoDatabaseRoute + "/users", args: []string{in.Database},
			body: map[string]any{fieldName: in.User, fieldPassword: password, fieldRoles: in.Roles},
		})
	})
}

// rotateMongoPassword sends the user's current roles back with the new password,
// because an update replaces them.
func rotateMongoPassword(ctx context.Context, api *backend, in mongoRotateInput) (any, error) {
	p, err := planCredential(ctx, api, in.Credential, login{user: in.User, database: in.Database})
	if err != nil {
		return nil, err
	}

	// Read last, so that a role somebody has just taken away is not given back.
	raw, err := api.get(ctx, mongoDatabaseRoute+"/users", in.Database)
	if err != nil {
		return nil, err
	}
	var users []struct {
		Name  string      `json:"name"`
		Roles []mongoRole `json:"roles"`
	}
	if err := json.Unmarshal(raw, &users); err != nil {
		return nil, fmt.Errorf("read the users: %w", err)
	}
	for _, user := range users {
		if user.Name != in.User {
			continue
		}
		return issue(ctx, api, p, func(ctx context.Context, password string) (json.RawMessage, error) {
			return api.send(ctx, request{
				method: http.MethodPut, route: mongoUserRoute, args: []string{in.Database, in.User},
				body: map[string]any{fieldRoles: user.Roles, fieldPassword: password},
			})
		})
	}
	return nil, fmt.Errorf("there is no user named %q in %q", in.User, in.Database)
}
